package slides

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lumina/internal/manuscript"
)

func TestResolveTheme(t *testing.T) {
	root := t.TempDir()
	targetDir := filepath.Join(root, "src", "deck1")
	tmplDir := filepath.Join(root, "templates", "default")
	academicTmplDir := filepath.Join(root, "templates", "academic")
	for _, d := range []string{targetDir, tmplDir, academicTmplDir} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(targetDir, "slides.md"), []byte("# Deck\n"), 0644); err != nil {
		t.Fatal(err)
	}

	t.Run("default slides.css from template dir", func(t *testing.T) {
		cssPath := filepath.Join(tmplDir, "slides.css")
		if err := os.WriteFile(cssPath, []byte("section { color: black; }"), 0644); err != nil {
			t.Fatal(err)
		}
		ms, err := manuscript.LoadFrom(root, "deck1")
		if err != nil {
			t.Fatal(err)
		}
		res, err := ResolveTheme(ms)
		if err != nil {
			t.Fatal(err)
		}
		if res.CSSPath != cssPath || res.BuiltinName != "" {
			t.Errorf("got %+v, want CSSPath=%q", res, cssPath)
		}
	})

	t.Run("named theme in templates/<theme>/slides.css", func(t *testing.T) {
		cssPath := filepath.Join(academicTmplDir, "slides.css")
		if err := os.WriteFile(cssPath, []byte("/* @theme academic */"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "metadata.yaml"), []byte("slides:\n  theme: academic\n"), 0644); err != nil {
			t.Fatal(err)
		}
		ms, err := manuscript.LoadFrom(root, "deck1")
		if err != nil {
			t.Fatal(err)
		}
		res, err := ResolveTheme(ms)
		if err != nil {
			t.Fatal(err)
		}
		if res.CSSPath != cssPath {
			t.Errorf("got %+v, want CSSPath=%q", res, cssPath)
		}
	})

	t.Run("built-in marp theme", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(targetDir, "metadata.yaml"), []byte("slides:\n  theme: gaia\n"), 0644); err != nil {
			t.Fatal(err)
		}
		ms, err := manuscript.LoadFrom(root, "deck1")
		if err != nil {
			t.Fatal(err)
		}
		res, err := ResolveTheme(ms)
		if err != nil {
			t.Fatal(err)
		}
		if res.CSSPath != "" || res.BuiltinName != "gaia" {
			t.Errorf("got %+v, want BuiltinName=gaia", res)
		}
	})

	t.Run("missing custom theme returns error", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(targetDir, "metadata.yaml"), []byte("slides:\n  theme: nonexistent\n"), 0644); err != nil {
			t.Fatal(err)
		}
		ms, err := manuscript.LoadFrom(root, "deck1")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ResolveTheme(ms); err == nil {
			t.Errorf("expected error for missing theme")
		}
	})
}

func TestPreprocessFastPathAndStaleness(t *testing.T) {
	root := t.TempDir()
	targetDir := filepath.Join(root, "src", "talk")
	figDir := filepath.Join(targetDir, "figures")
	if err := os.MkdirAll(figDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(figDir, "plot.png"), []byte("pngdata"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(targetDir, "metadata.yaml"), []byte("title: My Talk\nauthor: Alice\nslides:\n  theme: uncover\n"), 0644); err != nil {
		t.Fatal(err)
	}
	slidesPath := filepath.Join(targetDir, "slides.md")
	if err := os.WriteFile(slidesPath, []byte("---\nmarp: true\n---\n\n# {{title}}\n\nBy {{author}}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	ms, err := manuscript.LoadFrom(root, "talk")
	if err != nil {
		t.Fatal(err)
	}

	// Initially stale.
	stale, err := IsStale(ms)
	if err != nil || !stale {
		t.Fatalf("expected initially stale, got stale=%v err=%v", stale, err)
	}

	if err := Preprocess(ms, PreprocessOptions{}); err != nil {
		t.Fatalf("Preprocess failed: %v", err)
	}

	// Fresh after preprocess.
	stale, err = IsStale(ms)
	if err != nil || stale {
		t.Fatalf("expected fresh after preprocess, got stale=%v err=%v", stale, err)
	}

	staged, err := os.ReadFile(ms.IntermediateSlides())
	if err != nil {
		t.Fatal(err)
	}
	got := string(staged)
	for _, want := range []string{"theme: uncover", "# My Talk", "By Alice"} {
		if !strings.Contains(got, want) {
			t.Errorf("staged slides missing %q:\n%s", want, got)
		}
	}

	// Static figure should be staged.
	if _, err := os.Stat(filepath.Join(ms.LuminaSlidesDir(), "figures", "plot.png")); err != nil {
		t.Errorf("expected staged figure plot.png: %v", err)
	}

	// Touching slides.md makes it stale again.
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(slidesPath, future, future); err != nil {
		t.Fatal(err)
	}
	stale, err = IsStale(ms)
	if err != nil || !stale {
		t.Fatalf("expected stale after touching slides.md, got stale=%v err=%v", stale, err)
	}
}
