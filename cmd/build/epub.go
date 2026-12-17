package build

import (
	"os"

	"lumina/internal/logx"
	"lumina/internal/manuscript"
	"lumina/internal/pandoc"
	"lumina/internal/preprocess"
)

// BuildEPUB compiles the EPUB artifact for the manuscript.
func BuildEPUB(ms *manuscript.Manuscript, force bool) error {
	if err := preprocess.Run(ms, preprocess.Options{Force: force}); err != nil {
		return err
	}

	if err := pandoc.CheckPresent(ms.Runner, "pandoc", "pandoc-acro", "pandoc-crossref"); err != nil {
		return err
	}

	flags, err := epubFlags(ms)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(ms.BuildDir, 0755); err != nil {
		return err
	}

	inv := &pandoc.Invocation{
		Input:        ms.IntermediateSource(),
		MetadataFile: ms.IntermediateMeta(),
		Output:       ms.BuildPath("epub"),
		Filters:      []string{"pandoc-acro", "pandoc-crossref"},
		ExtraFlags:   flags,
		CSS:          preprocess.EpubCSSPath(ms),
	}

	logx.Step("compiling EPUB...")
	if err := inv.Run(ms); err != nil {
		return err
	}

	logx.Success("EPUB created: %s", ms.RelPath(ms.BuildPath("epub")))
	return nil
}

// epubFlags returns the pandoc flags for EPUB output. Unlike the LaTeX
// template, the EPUB writer ignores numbersections and toc in metadata and
// requires --number-sections and --toc on the command line.
func epubFlags(ms *manuscript.Manuscript) ([]string, error) {
	flags := []string{"--citeproc"}
	if number, _ := ms.RawMeta["numbersections"].(bool); number {
		flags = append(flags, "--number-sections")
	}
	if toc, _ := ms.RawMeta["toc"].(bool); toc {
		flags = append(flags, "--toc")
	}

	authorFilter, err := authorsFilter(ms)
	if err != nil {
		return nil, err
	}
	if authorFilter != "" {
		flags = append(flags, "--lua-filter", authorFilter)
	}
	return flags, nil
}
