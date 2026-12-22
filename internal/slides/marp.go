package slides

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"lumina/internal/config"
	"lumina/internal/logx"
	"lumina/internal/manuscript"
)

// Build preprocesses the slide deck (if stale or forced) and invokes Marp CLI
// via ms.Runner to emit build/<stem>_slides.<format> ("html", "pdf", or "pptx").
func Build(ms *manuscript.Manuscript, format string, force bool) error {
	if !slices.Contains(config.SlideFormats, format) {
		return fmt.Errorf("slides: unsupported format %q (want %s)", format, strings.Join(config.SlideFormats, ", "))
	}

	if err := Preprocess(ms, PreprocessOptions{Force: force}); err != nil {
		return err
	}

	if err := ms.Runner.CheckPresent("marp"); err != nil {
		return fmt.Errorf("slides build requires marp: %w", err)
	}

	if err := os.MkdirAll(ms.BuildDir, 0755); err != nil {
		return err
	}

	outPath := ms.SlidesBuildPath(format)
	args := marpArgs(ms, format, outPath)

	logx.Step("compiling slides (%s)...", strings.ToUpper(format))
	if err := ms.Runner.Run("marp", args, ms.LuminaSlidesDir()); err != nil {
		return fmt.Errorf("marp %s build failed: %w", format, err)
	}

	if format == "html" {
		if _, err := os.Stat(outPath); err == nil {
			if err := EmbedHTMLAssets(outPath, ms.LuminaSlidesDir()); err != nil {
				return err
			}
		}
	}

	logx.Success("slides (%s) created: %s", strings.ToUpper(format), ms.RelPath(outPath))
	return nil
}

func marpArgs(ms *manuscript.Manuscript, format, outPath string) []string {
	args := []string{
		"slides.md",
		"--html",
		"--allow-local-files",
	}
	if StagedThemePath(ms) != "" {
		args = append(args, "--theme", stagedThemeFile)
	}
	switch format {
	case "pdf":
		args = append(args, "--pdf")
	case "pptx":
		args = append(args, "--pptx")
	}
	args = append(args, "-o", outPath)
	return args
}
