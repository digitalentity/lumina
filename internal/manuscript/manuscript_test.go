package manuscript

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "lumina-manuscript-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	origWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get wd: %v", err)
	}
	defer func() {
		_ = os.Chdir(origWd)
	}()

	err = os.Chdir(tempDir)
	if err != nil {
		t.Fatalf("failed to change wd: %v", err)
	}

	t.Run("empty target returns ErrNoTarget", func(t *testing.T) {
		_, err := Load("")
		if !errors.Is(err, ErrNoTarget) {
			t.Errorf("expected ErrNoTarget, got %v", err)
		}
	})

	t.Run("absent manuscript.md returns ErrNoManuscript", func(t *testing.T) {
		_, err := Load("nonexistent")
		if !errors.Is(err, ErrNoManuscript) {
			t.Errorf("expected ErrNoManuscript, got %v", err)
		}
	})

	t.Run("valid target loading with default stem", func(t *testing.T) {
		targetDir := filepath.Join(tempDir, "src", "paper1")
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			t.Fatalf("failed to create target dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "manuscript.md"), []byte("# Paper 1"), 0644); err != nil {
			t.Fatalf("failed to write manuscript: %v", err)
		}

		ms, err := Load("paper1")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if ms.Target != "paper1" {
			t.Errorf("expected target 'paper1', got %s", ms.Target)
		}
		if ms.Stem != "paper1" {
			t.Errorf("expected stem 'paper1', got %s", ms.Stem)
		}
		expectedSource := filepath.Join(targetDir, "manuscript.md")
		if ms.Source != expectedSource {
			t.Errorf("expected source %s, got %s", expectedSource, ms.Source)
		}
		expectedIntermediate := filepath.Join(tempDir, ".lumina", "build", "manuscript.md")
		if ms.IntermediateSource() != expectedIntermediate {
			t.Errorf("expected intermediate source %s, got %s", expectedIntermediate, ms.IntermediateSource())
		}
		expectedBuildPath := filepath.Join(tempDir, "build", "paper1.pdf")
		if ms.BuildPath("pdf") != expectedBuildPath {
			t.Errorf("expected build path %s, got %s", expectedBuildPath, ms.BuildPath("pdf"))
		}
	})

	t.Run("valid target loading with custom output and template", func(t *testing.T) {
		targetDir := filepath.Join(tempDir, "src", "paper2")
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			t.Fatalf("failed to create target dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "manuscript.md"), []byte("# Paper 2"), 0644); err != nil {
			t.Fatalf("failed to write manuscript: %v", err)
		}

		tmplDir := filepath.Join(tempDir, "templates", "custom-tmpl")
		if err := os.MkdirAll(tmplDir, 0755); err != nil {
			t.Fatalf("failed to create template dir: %v", err)
		}

		metaContent := `
output: "final-paper"
template: "custom-tmpl"
`
		if err := os.WriteFile(filepath.Join(targetDir, "metadata.yaml"), []byte(metaContent), 0644); err != nil {
			t.Fatalf("failed to write metadata: %v", err)
		}

		ms, err := Load("paper2")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if ms.Stem != "final-paper" {
			t.Errorf("expected stem 'final-paper', got %s", ms.Stem)
		}
		if ms.TemplateDir != tmplDir {
			t.Errorf("expected template dir %s, got %s", tmplDir, ms.TemplateDir)
		}
		expectedBuildPath := filepath.Join(tempDir, "build", "final-paper.pdf")
		if ms.BuildPath("pdf") != expectedBuildPath {
			t.Errorf("expected build path %s, got %s", expectedBuildPath, ms.BuildPath("pdf"))
		}
	})

	t.Run("missing template returns error", func(t *testing.T) {
		targetDir := filepath.Join(tempDir, "src", "paper3")
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			t.Fatalf("failed to create target dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "manuscript.md"), []byte("# Paper 3"), 0644); err != nil {
			t.Fatalf("failed to write manuscript: %v", err)
		}

		metaContent := `template: "missing-tmpl"`
		if err := os.WriteFile(filepath.Join(targetDir, "metadata.yaml"), []byte(metaContent), 0644); err != nil {
			t.Fatalf("failed to write metadata: %v", err)
		}

		_, err := Load("paper3")
		if err == nil {
			t.Fatalf("expected error for missing template, got nil")
		}
	})

	t.Run("per-target publish directory resolves as template", func(t *testing.T) {
		targetDir := filepath.Join(tempDir, "src", "paper4")
		publishDir := filepath.Join(targetDir, "publish")
		if err := os.MkdirAll(publishDir, 0755); err != nil {
			t.Fatalf("failed to create publish dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "manuscript.md"), []byte("# Paper 4"), 0644); err != nil {
			t.Fatalf("failed to write manuscript: %v", err)
		}

		ms, err := Load("paper4")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if ms.TemplateDir != publishDir {
			t.Errorf("expected template dir %s, got %s", publishDir, ms.TemplateDir)
		}
	})

	t.Run("per-target custom template directory resolves", func(t *testing.T) {
		targetDir := filepath.Join(tempDir, "src", "paper5")
		targetTmplDir := filepath.Join(targetDir, "my-template")
		if err := os.MkdirAll(targetTmplDir, 0755); err != nil {
			t.Fatalf("failed to create template dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "manuscript.md"), []byte("# Paper 5"), 0644); err != nil {
			t.Fatalf("failed to write manuscript: %v", err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "metadata.yaml"), []byte("template: my-template\n"), 0644); err != nil {
			t.Fatalf("failed to write metadata: %v", err)
		}

		ms, err := Load("paper5")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if ms.TemplateDir != targetTmplDir {
			t.Errorf("expected template dir %s, got %s", targetTmplDir, ms.TemplateDir)
		}
	})

	t.Run("StylesPath and Vocabs parsing", func(t *testing.T) {
		valeIniPath := filepath.Join(tempDir, ".vale.ini")
		valeContent := `
StylesPath = .lumina/styles
Vocab = Default, Medical

[*]
BasedOnStyles = Vale
`
		if err := os.WriteFile(valeIniPath, []byte(valeContent), 0644); err != nil {
			t.Fatalf("failed to write .vale.ini: %v", err)
		}

		ms, err := Load("paper1")
		if err != nil {
			t.Fatalf("Load failed: %v", err)
		}

		expectedStyles := filepath.Join(tempDir, ".lumina", "styles")
		if ms.StylesPath() != expectedStyles {
			t.Errorf("expected StylesPath %s, got %s", expectedStyles, ms.StylesPath())
		}

		vocabs := ms.Vocabs()
		if len(vocabs) != 2 || vocabs[0] != "Default" || vocabs[1] != "Medical" {
			t.Errorf("expected [Default Medical], got %v", vocabs)
		}
	})

	t.Run("glob sources alpha-sorted and concatenated", func(t *testing.T) {
		targetDir := filepath.Join(tempDir, "src", "novel1")
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			t.Fatalf("failed to create target dir: %v", err)
		}
		files := map[string]string{
			"chapter_02.md": "# Chapter 2\n\nSecond.\n",
			"chapter_01.md": "# Chapter 1\n\nFirst.\n",
			"chapter_03.md": "# Chapter 3\n\nThird.",
			"notes.md":      "# Notes (should not match)\n",
			"metadata.yaml": "sources: \"chapter_*.md\"\n",
		}
		for name, body := range files {
			if err := os.WriteFile(filepath.Join(targetDir, name), []byte(body), 0644); err != nil {
				t.Fatalf("failed to write %s: %v", name, err)
			}
		}

		ms, err := Load("novel1")
		if err != nil {
			t.Fatalf("Load failed: %v", err)
		}

		if len(ms.Sources) != 3 {
			t.Fatalf("expected 3 sources, got %d: %v", len(ms.Sources), ms.Sources)
		}
		expectedOrder := []string{
			filepath.Join(targetDir, "chapter_01.md"),
			filepath.Join(targetDir, "chapter_02.md"),
			filepath.Join(targetDir, "chapter_03.md"),
		}
		for i, want := range expectedOrder {
			if ms.Sources[i] != want {
				t.Errorf("Sources[%d] = %q, want %q", i, ms.Sources[i], want)
			}
		}
		if ms.Source != expectedOrder[0] {
			t.Errorf("Source = %q, want %q", ms.Source, expectedOrder[0])
		}

		got, err := ms.ReadSource()
		if err != nil {
			t.Fatalf("ReadSource failed: %v", err)
		}
		wantBody := "# Chapter 1\n\nFirst.\n\n# Chapter 2\n\nSecond.\n\n# Chapter 3\n\nThird.\n"
		if string(got) != wantBody {
			t.Errorf("ReadSource() = %q, want %q", string(got), wantBody)
		}
	})

	t.Run("multiple source patterns deduplicate and preserve pattern order", func(t *testing.T) {
		targetDir := filepath.Join(tempDir, "src", "novel2")
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			t.Fatalf("failed to create target dir: %v", err)
		}
		for name, body := range map[string]string{
			"prologue.md":   "# Prologue\n",
			"chapter_01.md": "# Chapter 1\n",
			"chapter_02.md": "# Chapter 2\n",
			"metadata.yaml": "sources:\n  - prologue.md\n  - chapter_*.md\n  - chapter_01.md\n",
		} {
			if err := os.WriteFile(filepath.Join(targetDir, name), []byte(body), 0644); err != nil {
				t.Fatalf("failed to write %s: %v", name, err)
			}
		}

		ms, err := Load("novel2")
		if err != nil {
			t.Fatalf("Load failed: %v", err)
		}
		rels := ms.RelSources()
		want := []string{
			filepath.Join("src", "novel2", "prologue.md"),
			filepath.Join("src", "novel2", "chapter_01.md"),
			filepath.Join("src", "novel2", "chapter_02.md"),
		}
		if len(rels) != len(want) {
			t.Fatalf("RelSources() = %v, want %v", rels, want)
		}
		for i := range want {
			if rels[i] != want[i] {
				t.Errorf("RelSources()[%d] = %q, want %q", i, rels[i], want[i])
			}
		}
	})

	t.Run("glob matching no files returns ErrNoManuscript", func(t *testing.T) {
		targetDir := filepath.Join(tempDir, "src", "novel3")
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			t.Fatalf("failed to create target dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "metadata.yaml"), []byte("sources: \"chapter_*.md\"\n"), 0644); err != nil {
			t.Fatalf("failed to write metadata: %v", err)
		}

		_, err := Load("novel3")
		if !errors.Is(err, ErrNoManuscript) {
			t.Errorf("expected ErrNoManuscript, got %v", err)
		}
	})

	t.Run("source pattern escaping target directory is rejected", func(t *testing.T) {
		targetDir := filepath.Join(tempDir, "src", "novel4")
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			t.Fatalf("failed to create target dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "metadata.yaml"), []byte("sources: \"../*.md\"\n"), 0644); err != nil {
			t.Fatalf("failed to write metadata: %v", err)
		}

		_, err := Load("novel4")
		if err == nil {
			t.Fatalf("expected error for escaping source pattern, got nil")
		}
	})

	t.Run("slides-only target loads cleanly", func(t *testing.T) {
		targetDir := filepath.Join(tempDir, "src", "talk1")
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			t.Fatalf("failed to create target dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "slides.md"), []byte("---\nmarp: true\n---\n# Talk 1\n"), 0644); err != nil {
			t.Fatalf("failed to write slides: %v", err)
		}

		ms, err := Load("talk1")
		if err != nil {
			t.Fatalf("Load failed: %v", err)
		}
		if ms.HasManuscript() {
			t.Errorf("expected HasManuscript() == false")
		}
		if !ms.HasSlides() {
			t.Errorf("expected HasSlides() == true")
		}
		if _, err := ms.ReadSource(); !errors.Is(err, ErrNoManuscript) {
			t.Errorf("expected ErrNoManuscript from ReadSource(), got %v", err)
		}
		data, err := ms.ReadSlides()
		if err != nil {
			t.Fatalf("ReadSlides failed: %v", err)
		}
		if string(data) != "---\nmarp: true\n---\n# Talk 1\n" {
			t.Errorf("unexpected slides content: %q", string(data))
		}
		if got, want := ms.SlidesBuildPath("pdf"), filepath.Join(tempDir, "build", "talk1_slides.pdf"); got != want {
			t.Errorf("SlidesBuildPath(pdf) = %q, want %q", got, want)
		}
		if got, want := ms.IntermediateSlides(), filepath.Join(tempDir, ".lumina", "slides", "slides.md"); got != want {
			t.Errorf("IntermediateSlides() = %q, want %q", got, want)
		}
	})

	t.Run("paired target resolves both manuscript and custom slides.source", func(t *testing.T) {
		targetDir := filepath.Join(tempDir, "src", "paired1")
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			t.Fatalf("failed to create target dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "manuscript.md"), []byte("# Paper\n"), 0644); err != nil {
			t.Fatalf("failed to write manuscript: %v", err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "deck.md"), []byte("# Deck\n"), 0644); err != nil {
			t.Fatalf("failed to write deck: %v", err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "metadata.yaml"), []byte("slides:\n  source: deck.md\n"), 0644); err != nil {
			t.Fatalf("failed to write metadata: %v", err)
		}

		ms, err := Load("paired1")
		if err != nil {
			t.Fatalf("Load failed: %v", err)
		}
		if !ms.HasManuscript() || !ms.HasSlides() {
			t.Errorf("expected both manuscript and slides to be present")
		}
		if got, want := ms.SlidesSource, filepath.Join(targetDir, "deck.md"); got != want {
			t.Errorf("SlidesSource = %q, want %q", got, want)
		}
	})

	t.Run("missing explicit slides.source returns ErrNoSlides", func(t *testing.T) {
		targetDir := filepath.Join(tempDir, "src", "missing-slides")
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			t.Fatalf("failed to create target dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "manuscript.md"), []byte("# Paper\n"), 0644); err != nil {
			t.Fatalf("failed to write manuscript: %v", err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, "metadata.yaml"), []byte("slides:\n  source: missing.md\n"), 0644); err != nil {
			t.Fatalf("failed to write metadata: %v", err)
		}

		_, err := Load("missing-slides")
		if !errors.Is(err, ErrNoSlides) {
			t.Errorf("expected ErrNoSlides, got %v", err)
		}
	})
}
