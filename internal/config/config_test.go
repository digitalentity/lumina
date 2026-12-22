package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "lumina-config-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	t.Run("absent file returns defaults", func(t *testing.T) {
		cfg, err := LoadConfig(tempDir)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		expected := Config{
			PDFEngine:  "xelatex",
			Formats:    []string{"pdf", "docx", "tex", "zip", "epub"},
			Runner:     "host",
			ToolsImage: "lumina-tools:latest",
			Text: TextConfig{
				Detect: DetectConfig{
					Threshold:     60,
					IgnorePhrases: []string{},
				},
			},
			Slides: SlidesGlobalConfig{
				Formats: []string{"html", "pdf"},
			},
		}
		if !reflect.DeepEqual(cfg, expected) {
			t.Errorf("got %+v, expected %+v", cfg, expected)
		}
	})

	t.Run("valid custom config", func(t *testing.T) {
		content := `
pdf-engine: lualatex
formats:
  - pdf
  - tex
runner: docker
tools-image: custom-image:v1
`
		err := os.WriteFile(filepath.Join(tempDir, "lumina.yaml"), []byte(content), 0644)
		if err != nil {
			t.Fatalf("failed to write config file: %v", err)
		}

		cfg, err := LoadConfig(tempDir)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		expected := Config{
			PDFEngine:  "lualatex",
			Formats:    []string{"pdf", "tex"},
			Runner:     "docker",
			ToolsImage: "custom-image:v1",
			Text: TextConfig{
				Detect: DetectConfig{
					Threshold:     60,
					IgnorePhrases: []string{},
				},
			},
			Slides: SlidesGlobalConfig{
				Formats: []string{"html", "pdf"},
			},
		}
		if !reflect.DeepEqual(cfg, expected) {
			t.Errorf("got %+v, expected %+v", cfg, expected)
		}
	})

	t.Run("nested text.detect config", func(t *testing.T) {
		content := `
text:
  detect:
    threshold: 75
    ignore_phrases:
      - "in conclusion"
      - "furthermore"
`
		if err := os.WriteFile(filepath.Join(tempDir, "lumina.yaml"), []byte(content), 0644); err != nil {
			t.Fatalf("failed to write config file: %v", err)
		}

		cfg, err := LoadConfig(tempDir)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if cfg.Text.Detect.Threshold != 75 {
			t.Errorf("expected threshold 75, got %d", cfg.Text.Detect.Threshold)
		}
		expectedIgnore := []string{"in conclusion", "furthermore"}
		if !reflect.DeepEqual(cfg.Text.Detect.IgnorePhrases, expectedIgnore) {
			t.Errorf("got ignore_phrases %+v, expected %+v", cfg.Text.Detect.IgnorePhrases, expectedIgnore)
		}
		// Fields left unset in lumina.yaml still default.
		if cfg.PDFEngine != "xelatex" {
			t.Errorf("expected default pdf-engine, got %q", cfg.PDFEngine)
		}
	})

	t.Run("text.detect defaults when omitted", func(t *testing.T) {
		content := `
pdf-engine: lualatex
`
		if err := os.WriteFile(filepath.Join(tempDir, "lumina.yaml"), []byte(content), 0644); err != nil {
			t.Fatalf("failed to write config file: %v", err)
		}

		cfg, err := LoadConfig(tempDir)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if cfg.Text.Detect.Threshold != 60 {
			t.Errorf("expected default threshold 60, got %d", cfg.Text.Detect.Threshold)
		}
		if len(cfg.Text.Detect.IgnorePhrases) != 0 {
			t.Errorf("expected empty ignore_phrases, got %+v", cfg.Text.Detect.IgnorePhrases)
		}
		if !reflect.DeepEqual(cfg.Slides.Formats, []string{"html", "pdf"}) {
			t.Errorf("expected default slides.formats, got %+v", cfg.Slides.Formats)
		}
	})

	t.Run("custom slides.formats config", func(t *testing.T) {
		content := `
slides:
  formats:
    - pdf
    - pptx
`
		if err := os.WriteFile(filepath.Join(tempDir, "lumina.yaml"), []byte(content), 0644); err != nil {
			t.Fatalf("failed to write config file: %v", err)
		}

		cfg, err := LoadConfig(tempDir)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		expected := []string{"pdf", "pptx"}
		if !reflect.DeepEqual(cfg.Slides.Formats, expected) {
			t.Errorf("got slides.formats %+v, expected %+v", cfg.Slides.Formats, expected)
		}
	})

	t.Run("loads .env file", func(t *testing.T) {
		tempDir, err := os.MkdirTemp("", "lumina-config-env-test")
		if err != nil {
			t.Fatalf("failed to create temp dir: %v", err)
		}
		defer os.RemoveAll(tempDir)

		envContent := "TEST_ENV_VAR=hello_env"
		err = os.WriteFile(filepath.Join(tempDir, ".env"), []byte(envContent), 0644)
		if err != nil {
			t.Fatalf("failed to write .env file: %v", err)
		}

		defer os.Unsetenv("TEST_ENV_VAR")

		_, err = LoadConfig(tempDir)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if os.Getenv("TEST_ENV_VAR") != "hello_env" {
			t.Errorf("expected TEST_ENV_VAR to be 'hello_env', got %q", os.Getenv("TEST_ENV_VAR"))
		}
	})
}

func TestLoadMetadata(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "lumina-meta-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	t.Run("absent file returns empty", func(t *testing.T) {
		meta, raw, err := LoadMetadata(tempDir)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if meta.WordLimit != 0 {
			t.Errorf("expected wordlimit 0, got %d", meta.WordLimit)
		}
		if meta.Mermaid.Renderer != DefaultMermaidRenderer {
			t.Errorf("expected default renderer %q, got %q", DefaultMermaidRenderer, meta.Mermaid.Renderer)
		}
		if len(raw) != 0 {
			t.Errorf("expected empty raw map, got %+v", raw)
		}
	})

	t.Run("valid metadata with splits and mermaid defaults", func(t *testing.T) {
		content := `
title: "A Great Paper"
author: "Alice"
wordlimit: 3000
output: "custom-paper"
template: "ieee"
acronyms:
  API: "Application Programming Interface"
  CLI: "Command Line Interface"
`
		err := os.WriteFile(filepath.Join(tempDir, "metadata.yaml"), []byte(content), 0644)
		if err != nil {
			t.Fatalf("failed to write metadata file: %v", err)
		}

		meta, raw, err := LoadMetadata(tempDir)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if meta.WordLimit != 3000 {
			t.Errorf("expected wordlimit 3000, got %d", meta.WordLimit)
		}
		if meta.Output != "custom-paper" {
			t.Errorf("expected output 'custom-paper', got %q", meta.Output)
		}
		if meta.Template != "ieee" {
			t.Errorf("expected template 'ieee', got %q", meta.Template)
		}
		if meta.Mermaid.Renderer != "merman" {
			t.Errorf("expected default mermaid renderer 'merman', got %q", meta.Mermaid.Renderer)
		}

		// wordlimit, output, template, mermaid are stripped (lumina-only); acronyms is reshaped into
		// pandoc-acro's schema and forwarded, not stripped.
		expectedRaw := map[string]any{
			"title":  "A Great Paper",
			"author": "Alice",
			"acronyms": map[string]any{
				"API": map[string]any{"short": "API", "long": "Application Programming Interface"},
				"CLI": map[string]any{"short": "CLI", "long": "Command Line Interface"},
			},
		}
		if !reflect.DeepEqual(raw, expectedRaw) {
			t.Errorf("got raw metadata %+v, expected %+v", raw, expectedRaw)
		}
	})

	t.Run("mermaid config variations", func(t *testing.T) {
		cases := []struct {
			name        string
			yaml        string
			wantRen     string
			wantErrSub  string
		}{
			{
				name:    "explicit mmdc",
				yaml:    "mermaid:\n  renderer: mmdc\n",
				wantRen: "mmdc",
			},
			{
				name:    "explicit merman",
				yaml:    "mermaid:\n  renderer: merman\n",
				wantRen: "merman",
			},
			{
				name:    "empty renderer string defaults to merman",
				yaml:    "mermaid:\n  renderer: \"\"\n",
				wantRen: "merman",
			},
			{
				name:    "null renderer defaults to merman",
				yaml:    "mermaid:\n  renderer: null\n",
				wantRen: "merman",
			},
			{
				name:    "null mermaid map defaults to merman",
				yaml:    "mermaid: null\n",
				wantRen: "merman",
			},
			{
				name:       "non-map mermaid rejects",
				yaml:       "mermaid: merman\n",
				wantErrSub: "metadata.yaml: mermaid: must be a map",
			},
			{
				name:       "non-string renderer rejects",
				yaml:       "mermaid:\n  renderer: 123\n",
				wantErrSub: "metadata.yaml: mermaid.renderer: must be a string",
			},
			{
				name:       "unknown renderer rejects",
				yaml:       "mermaid:\n  renderer: unknown\n",
				wantErrSub: `metadata.yaml: mermaid.renderer: unknown renderer "unknown" (want merman, mmdc)`,
			},
			{
				name:       "unknown sub-key rejects",
				yaml:       "mermaid:\n  theme: dark\n",
				wantErrSub: `metadata.yaml: mermaid: unknown key "theme"`,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				subDir := filepath.Join(tempDir, tc.name)
				_ = os.MkdirAll(subDir, 0755)
				if err := os.WriteFile(filepath.Join(subDir, "metadata.yaml"), []byte(tc.yaml), 0644); err != nil {
					t.Fatalf("failed to write metadata file: %v", err)
				}

				m, raw, err := LoadMetadata(subDir)
				if tc.wantErrSub != "" {
					if err == nil || err.Error() != tc.wantErrSub {
						t.Fatalf("expected error %q, got %v", tc.wantErrSub, err)
					}
					return
				}

				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if m.Mermaid.Renderer != tc.wantRen {
					t.Errorf("renderer = %q, want %q", m.Mermaid.Renderer, tc.wantRen)
				}
				if _, ok := raw["mermaid"]; ok {
					t.Errorf("expected raw to not contain 'mermaid', got %+v", raw)
				}
			})
		}
	})

	t.Run("sources config variations", func(t *testing.T) {
		cases := []struct {
			name    string
			yaml    string
			want    []string
			wantErr bool
		}{
			{
				name: "single glob string",
				yaml: "sources: \"chapter_*.md\"\n",
				want: []string{"chapter_*.md"},
			},
			{
				name: "list of globs",
				yaml: "sources:\n  - prologue.md\n  - chapter_*.md\n  - epilogue.md\n",
				want: []string{"prologue.md", "chapter_*.md", "epilogue.md"},
			},
			{
				name: "null sources",
				yaml: "sources: null\n",
				want: nil,
			},
			{
				name:    "non-string entry rejects",
				yaml:    "sources:\n  - 123\n",
				wantErr: true,
			},
			{
				name:    "map sources rejects",
				yaml:    "sources:\n  glob: chapter_*.md\n",
				wantErr: true,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				subDir := filepath.Join(tempDir, "sources-"+tc.name)
				_ = os.MkdirAll(subDir, 0755)
				if err := os.WriteFile(filepath.Join(subDir, "metadata.yaml"), []byte(tc.yaml), 0644); err != nil {
					t.Fatalf("failed to write metadata file: %v", err)
				}

				m, raw, err := LoadMetadata(subDir)
				if tc.wantErr {
					if err == nil {
						t.Fatalf("expected error, got nil")
					}
					return
				}
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if !reflect.DeepEqual(m.Sources, tc.want) {
					t.Errorf("sources = %v, want %v", m.Sources, tc.want)
				}
				if _, ok := raw["sources"]; ok {
					t.Errorf("expected raw to not contain 'sources', got %+v", raw)
				}
			})
		}
	})

	t.Run("slides config variations", func(t *testing.T) {
		intPtr := func(n int) *int { return &n }
		cases := []struct {
			name    string
			yaml    string
			want    SlidesMetadata
			wantErr string
		}{
			{
				name: "full valid slides block",
				yaml: "slides:\n  theme: academic\n  formats: [html, pptx]\n  source: deck.md\n  refs-per-slide: 6\n",
				want: SlidesMetadata{
					Theme:        "academic",
					Formats:      []string{"html", "pptx"},
					Source:       "deck.md",
					RefsPerSlide: intPtr(6),
				},
			},
			{
				name: "zero refs-per-slide disables pagination",
				yaml: "slides:\n  refs-per-slide: 0\n",
				want: SlidesMetadata{
					RefsPerSlide: intPtr(0),
				},
			},
			{
				name: "null slides block",
				yaml: "slides: null\n",
				want: SlidesMetadata{},
			},
			{
				name:    "non-map slides rejects",
				yaml:    "slides: true\n",
				wantErr: "metadata.yaml: slides: must be a map",
			},
			{
				name:    "unknown key rejects",
				yaml:    "slides:\n  unknown: 1\n",
				wantErr: `metadata.yaml: slides: unknown key "unknown"`,
			},
			{
				name:    "invalid format rejects",
				yaml:    "slides:\n  formats: [pdf, keynote]\n",
				wantErr: `metadata.yaml: slides.formats: unknown format "keynote" (want html, pdf, pptx)`,
			},
			{
				name:    "negative refs-per-slide rejects",
				yaml:    "slides:\n  refs-per-slide: -1\n",
				wantErr: "metadata.yaml: slides.refs-per-slide: must be >= 0",
			},
			{
				name:    "absolute source rejects",
				yaml:    "slides:\n  source: /etc/passwd\n",
				wantErr: `metadata.yaml: slides.source: "/etc/passwd" must be relative to target directory`,
			},
			{
				name:    "escaping source rejects",
				yaml:    "slides:\n  source: ../other.md\n",
				wantErr: `metadata.yaml: slides.source: "../other.md" escapes target directory`,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				subDir := filepath.Join(tempDir, "slides-"+tc.name)
				_ = os.MkdirAll(subDir, 0755)
				if err := os.WriteFile(filepath.Join(subDir, "metadata.yaml"), []byte(tc.yaml), 0644); err != nil {
					t.Fatalf("failed to write metadata file: %v", err)
				}

				m, raw, err := LoadMetadata(subDir)
				if tc.wantErr != "" {
					if err == nil || err.Error() != tc.wantErr {
						t.Fatalf("expected error %q, got %v", tc.wantErr, err)
					}
					return
				}
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if !reflect.DeepEqual(m.Slides, tc.want) {
					t.Errorf("slides = %+v, want %+v", m.Slides, tc.want)
				}
				if _, ok := raw["slides"]; ok {
					t.Errorf("expected raw to not contain 'slides', got %+v", raw)
				}
			})
		}

		// Verify EffectiveRefsPerSlide helper.
		var unset SlidesMetadata
		if got := unset.EffectiveRefsPerSlide(); got != DefaultSlideRefsPerSlide {
			t.Errorf("unset EffectiveRefsPerSlide() = %d, want %d", got, DefaultSlideRefsPerSlide)
		}
		zero := SlidesMetadata{RefsPerSlide: intPtr(0)}
		if got := zero.EffectiveRefsPerSlide(); got != 0 {
			t.Errorf("zero EffectiveRefsPerSlide() = %d, want 0", got)
		}
	})
}

func TestAcroSchema(t *testing.T) {
	in := map[string]any{
		"API": "Application Programming Interface",
		"CLI": map[string]any{"short": "CLI", "long": "Command Line Interface", "long-plural": "es"},
	}

	got := acroSchema(in)

	expected := map[string]any{
		"API": map[string]any{"short": "API", "long": "Application Programming Interface"},
		"CLI": map[string]any{"short": "CLI", "long": "Command Line Interface", "long-plural": "es"},
	}
	if !reflect.DeepEqual(got, expected) {
		t.Errorf("got %+v, expected %+v", got, expected)
	}
}

func TestAsInt(t *testing.T) {
	for _, tc := range []struct {
		name   string
		val    any
		want   int
		wantOk bool
	}{
		{"int", int(1500), 1500, true},
		{"int64", int64(1500), 1500, true},
		{"uint64", uint64(1500), 1500, true},
		{"string", "1500", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := asInt(tc.val)
			if ok != tc.wantOk || got != tc.want {
				t.Errorf("asInt(%v) = (%d, %v), expected (%d, %v)", tc.val, got, ok, tc.want, tc.wantOk)
			}
		})
	}
}
