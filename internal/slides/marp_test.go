package slides

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"lumina/internal/manuscript"
)

type fakeRunner struct {
	calls []runnerCall
}

type runnerCall struct {
	tool string
	args []string
	cwd  string
}

func (f *fakeRunner) Run(tool string, args []string, cwd string) error {
	f.calls = append(f.calls, runnerCall{tool: tool, args: append([]string(nil), args...), cwd: cwd})
	return nil
}

func (f *fakeRunner) Capture(tool string, args []string, cwd string) ([]byte, error) {
	f.calls = append(f.calls, runnerCall{tool: tool, args: append([]string(nil), args...), cwd: cwd})
	return nil, nil
}

func (f *fakeRunner) CheckPresent(tool string) error {
	return nil
}

func TestBuildInvokesMarp(t *testing.T) {
	root := t.TempDir()
	targetDir := filepath.Join(root, "src", "deck")
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(targetDir, "slides.md"), []byte("---\nmarp: true\n---\n# Hi\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(targetDir, "slides.css"), []byte("section { color: navy; }"), 0644); err != nil {
		t.Fatal(err)
	}

	ms, err := manuscript.LoadFrom(root, "deck")
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeRunner{}
	ms.Runner = fake

	for _, tc := range []struct {
		format   string
		wantArgs []string
	}{
		{
			format: "html",
			wantArgs: []string{
				"slides.md", "--html", "--allow-local-files",
				"--theme", "theme.css",
				"-o", ms.SlidesBuildPath("html"),
			},
		},
		{
			format: "pdf",
			wantArgs: []string{
				"slides.md", "--html", "--allow-local-files",
				"--theme", "theme.css",
				"--pdf",
				"-o", ms.SlidesBuildPath("pdf"),
			},
		},
		{
			format: "pptx",
			wantArgs: []string{
				"slides.md", "--html", "--allow-local-files",
				"--theme", "theme.css",
				"--pptx",
				"-o", ms.SlidesBuildPath("pptx"),
			},
		},
	} {
		t.Run(tc.format, func(t *testing.T) {
			fake.calls = nil
			if err := Build(ms, tc.format, false); err != nil {
				t.Fatalf("Build(%s) failed: %v", tc.format, err)
			}
			if len(fake.calls) != 1 {
				t.Fatalf("expected 1 runner call, got %d", len(fake.calls))
			}
			got := fake.calls[0]
			if got.tool != "marp" {
				t.Errorf("tool = %q, want marp", got.tool)
			}
			if got.cwd != ms.LuminaSlidesDir() {
				t.Errorf("cwd = %q, want %q", got.cwd, ms.LuminaSlidesDir())
			}
			if !reflect.DeepEqual(got.args, tc.wantArgs) {
				t.Errorf("args = %v, want %v", got.args, tc.wantArgs)
			}
		})
	}

	t.Run("unsupported format rejected", func(t *testing.T) {
		if err := Build(ms, "keynote", false); err == nil {
			t.Errorf("expected error for unsupported format")
		}
	})
}
