package build

import (
	"reflect"
	"testing"

	"lumina/internal/config"
	"lumina/internal/manuscript"
)

func TestResolveBuildFormats(t *testing.T) {
	paired := &manuscript.Manuscript{
		Sources:      []string{"src/p/manuscript.md"},
		SlidesSource: "src/p/slides.md",
		Config: config.Config{
			Formats: []string{"pdf", "docx"},
			Slides:  config.SlidesGlobalConfig{Formats: []string{"html", "pdf"}},
		},
	}

	slidesOnly := &manuscript.Manuscript{
		SlidesSource: "src/s/slides.md",
		Config: config.Config{
			Formats: []string{"pdf", "docx"},
			Slides:  config.SlidesGlobalConfig{Formats: []string{"html", "pdf"}},
		},
		Meta: config.LuminaMetadata{
			Slides: config.SlidesMetadata{Formats: []string{"pdf", "pptx"}},
		},
	}

	t.Run("bare build on paired target uses manuscript formats", func(t *testing.T) {
		got := resolveBuildFormats(paired, buildFlagSet{})
		want := []string{"pdf", "docx"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("bare build on slides-only target auto-detects slide formats", func(t *testing.T) {
		got := resolveBuildFormats(slidesOnly, buildFlagSet{})
		want := []string{"slides-pdf", "slides-pptx"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("--slides flag expands configured slide formats and deduplicates", func(t *testing.T) {
		got := resolveBuildFormats(paired, buildFlagSet{slides: true, slidesPDF: true, slidesPPTX: true})
		want := []string{"slides-html", "slides-pdf", "slides-pptx"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
}
