package build

import (
	"archive/zip"
	"encoding/base64"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"lumina/internal/docx"
	"lumina/internal/manuscript"
	"lumina/internal/preprocess"
)

type recordingRunner struct {
	calls [][]string
	cwds  []string
}

func (r *recordingRunner) Run(tool string, args []string, cwd string) error {
	r.calls = append(r.calls, append([]string{tool}, args...))
	r.cwds = append(r.cwds, cwd)
	return nil
}

func (r *recordingRunner) Capture(string, []string, string) ([]byte, error) { return nil, nil }
func (r *recordingRunner) CheckPresent(string) error                        { return nil }

func TestEpubFlags(t *testing.T) {
	t.Run("minimal metadata", func(t *testing.T) {
		ms, _ := newDocxTestManuscript(t, map[string]any{"title": "Book"})
		got, err := epubFlags(ms)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := []string{"--citeproc"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("numbersections, toc, and structured authors", func(t *testing.T) {
		ms, _ := newDocxTestManuscript(t, map[string]any{
			"title":          "Book",
			"numbersections": true,
			"toc":            true,
			"author": []any{
				map[string]any{"name": "Jane Doe", "affiliation": "Uni A"},
			},
		})
		got, err := epubFlags(ms)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := []string{"--citeproc", "--number-sections", "--toc", "--lua-filter", docx.AuthorFilterName}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
		if _, err := os.Stat(filepath.Join(ms.LuminaBuildDir(), docx.AuthorFilterName)); err != nil {
			t.Errorf("expected authors.lua to be written: %v", err)
		}
	})
}

func TestBuildEPUBInvocation(t *testing.T) {
	root := t.TempDir()
	targetDir := filepath.Join(root, "src", "book")
	templateDir := filepath.Join(root, "templates", "default")
	_ = os.MkdirAll(targetDir, 0755)
	_ = os.MkdirAll(templateDir, 0755)

	mPath := filepath.Join(targetDir, "manuscript.md")
	_ = os.WriteFile(mPath, []byte("# Chapter 1\n\nHello.\n"), 0644)
	_ = os.WriteFile(filepath.Join(templateDir, "epub.css"), []byte("body { font-family: serif; }\n"), 0644)

	rec := &recordingRunner{}
	ms := &manuscript.Manuscript{
		Root:        root,
		ProjectRoot: root,
		Target:      "book",
		TargetDir:   targetDir,
		Source:      mPath,
		BibPath:     filepath.Join(targetDir, "references.bib"),
		FiguresDir:  filepath.Join(targetDir, "figures"),
		LuminaDir:   filepath.Join(root, ".lumina"),
		BuildDir:    filepath.Join(root, "build"),
		Stem:        "my-book",
		TemplateDir: templateDir,
		RawMeta: map[string]any{
			"title":          "My Book",
			"numbersections": true,
			"toc":            true,
		},
		Runner: rec,
	}

	if err := BuildEPUB(ms, false); err != nil {
		t.Fatalf("BuildEPUB failed: %v", err)
	}
	if len(rec.calls) != 1 {
		t.Fatalf("expected 1 pandoc call, got %d: %v", len(rec.calls), rec.calls)
	}

	call := rec.calls[0]
	if call[0] != "pandoc" {
		t.Fatalf("expected pandoc tool, got %q", call[0])
	}
	if !slices.Contains(call, "--css") {
		t.Errorf("expected --css in args: %v", call)
	}
	if !slices.Contains(call, filepath.Join(ms.LuminaBuildDir(), "epub.css")) {
		t.Errorf("expected staged epub.css in args: %v", call)
	}
	if !slices.Contains(call, "--number-sections") || !slices.Contains(call, "--toc") {
		t.Errorf("expected --number-sections and --toc in args: %v", call)
	}
	if !slices.Contains(call, ms.BuildPath("epub")) {
		t.Errorf("expected output path %q in args: %v", ms.BuildPath("epub"), call)
	}
}

func TestBuildEPUBWithPandoc(t *testing.T) {
	if _, err := exec.LookPath("pandoc"); err != nil {
		t.Skip("pandoc not installed")
	}

	// Minimal 1x1 PNG.
	pngBytes, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	targetDir := filepath.Join(root, "src", "book")
	figuresDir := filepath.Join(targetDir, "figures")
	templateDir := filepath.Join(root, "templates", "default")
	_ = os.MkdirAll(figuresDir, 0755)
	_ = os.MkdirAll(templateDir, 0755)

	mPath := filepath.Join(targetDir, "manuscript.md")
	_ = os.WriteFile(mPath, []byte("# Introduction\n\nHello world.\n\n## Details\n\nMore text.\n"), 0644)
	_ = os.WriteFile(filepath.Join(figuresDir, "cover.png"), pngBytes, 0644)
	_ = os.WriteFile(filepath.Join(templateDir, "epub.css"), []byte("body { line-height: 1.6; }\n"), 0644)

	ms := &manuscript.Manuscript{
		Root:        root,
		ProjectRoot: root,
		Target:      "book",
		TargetDir:   targetDir,
		Source:      mPath,
		BibPath:     filepath.Join(targetDir, "references.bib"),
		FiguresDir:  figuresDir,
		LuminaDir:   filepath.Join(root, ".lumina"),
		BuildDir:    filepath.Join(root, "build"),
		Stem:        "book",
		TemplateDir: templateDir,
		RawMeta: map[string]any{
			"title":          "E2E EPUB Test",
			"author":         []any{map[string]any{"name": "Ada Lovelace", "affiliation": "Analytical Lab"}},
			"cover-image":    "cover.png",
			"numbersections": true,
			"toc":            true,
		},
		Runner: &recordingRunner{},
	}

	if err := preprocess.Run(ms, preprocess.Options{}); err != nil {
		t.Fatalf("preprocess.Run failed: %v", err)
	}
	flags, err := epubFlags(ms)
	if err != nil {
		t.Fatalf("epubFlags failed: %v", err)
	}
	_ = os.MkdirAll(ms.BuildDir, 0755)
	outPath := ms.BuildPath("epub")

	args := []string{"--metadata-file", ms.IntermediateMeta()}
	if css := preprocess.EpubCSSPath(ms); css != "" {
		args = append(args, "--css", css)
	}
	args = append(args, flags...)
	args = append(args, "-o", outPath, ms.IntermediateSource())

	cmd := exec.Command("pandoc", args...)
	cmd.Dir = ms.LuminaBuildDir()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pandoc epub failed: %v\n%s", err, out)
	}

	zr, err := zip.OpenReader(outPath)
	if err != nil {
		t.Fatalf("open epub zip: %v", err)
	}
	defer zr.Close()

	files := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(data)
	}

	if _, ok := files["EPUB/media/cover.png"]; !ok {
		t.Errorf("expected EPUB/media/cover.png in archive")
	}
	if css, ok := files["EPUB/styles/stylesheet1.css"]; !ok || !strings.Contains(css, "line-height: 1.6") {
		t.Errorf("expected custom epub.css in stylesheet1.css, got %q", css)
	}
	if opf := files["EPUB/content.opf"]; !strings.Contains(opf, `<itemref idref="nav"`) {
		t.Errorf("expected nav in OPF spine when toc: true, got:\n%s", opf)
	}
	if titlePage := files["EPUB/text/title_page.xhtml"]; !strings.Contains(titlePage, "Ada Lovelace") || strings.Contains(titlePage, ">true<") {
		t.Errorf("expected flattened structured author in title page, got:\n%s", titlePage)
	}
	if ch := files["EPUB/text/ch001.xhtml"]; !strings.Contains(ch, `header-section-number`) {
		t.Errorf("expected numbered section in ch001.xhtml, got:\n%s", ch)
	}
}
