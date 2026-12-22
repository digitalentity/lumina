package build

import (
	"slices"

	"lumina/internal/manuscript"
	"lumina/internal/slides"
)

type buildFlagSet struct {
	pdf        bool
	docx       bool
	epub       bool
	tex        bool
	zip        bool
	slides     bool
	slidesHTML bool
	slidesPDF  bool
	slidesPPTX bool
}

// BuildSlides compiles a Marp slide deck in the requested format ("html", "pdf", or "pptx").
func BuildSlides(ms *manuscript.Manuscript, format string, force bool) error {
	return slides.Build(ms, format, force)
}

func configuredSlideFormats(ms *manuscript.Manuscript) []string {
	if len(ms.Meta.Slides.Formats) > 0 {
		return ms.Meta.Slides.Formats
	}
	if len(ms.Config.Slides.Formats) > 0 {
		return ms.Config.Slides.Formats
	}
	return []string{"html", "pdf"}
}

func resolveBuildFormats(ms *manuscript.Manuscript, flags buildFlagSet) []string {
	formats := []string{}
	appendUnique := func(f string) {
		if !slices.Contains(formats, f) {
			formats = append(formats, f)
		}
	}

	if flags.pdf {
		appendUnique("pdf")
	}
	if flags.docx {
		appendUnique("docx")
	}
	if flags.epub {
		appendUnique("epub")
	}
	if flags.tex {
		appendUnique("tex")
	}
	if flags.zip {
		appendUnique("zip")
	}
	if flags.slides {
		for _, sf := range configuredSlideFormats(ms) {
			appendUnique("slides-" + sf)
		}
	}
	if flags.slidesHTML {
		appendUnique("slides-html")
	}
	if flags.slidesPDF {
		appendUnique("slides-pdf")
	}
	if flags.slidesPPTX {
		appendUnique("slides-pptx")
	}

	if len(formats) > 0 {
		return formats
	}

	// Bare `lumina build <target>` on a slides-only target auto-detects slide formats.
	if !ms.HasManuscript() && ms.HasSlides() {
		for _, sf := range configuredSlideFormats(ms) {
			appendUnique("slides-" + sf)
		}
		return formats
	}

	return ms.Config.Formats
}
