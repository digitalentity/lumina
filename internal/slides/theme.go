package slides

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"lumina/internal/manuscript"
)

const (
	slidesCSSFileName  = "slides.css"
	stagedThemeFile    = "theme.css"
)

var builtinMarpThemes = []string{"default", "gaia", "uncover"}

// ThemeResolution describes the resolved slide theme.
type ThemeResolution struct {
	CSSPath     string // absolute path to custom CSS file, or ""
	BuiltinName string // Marp built-in theme name (default/gaia/uncover), or ""
}

// ResolveTheme locates the CSS theme for a slide target, following Lumina's
// one-directory-per-template convention (`templates/<template>/slides.css`).
//
// Resolution order when slides.theme is set:
//  1. src/<target>/<theme> (or <theme>.css)
//  2. src/<target>/<theme>/slides.css
//  3. templates/<theme>/slides.css
//  4. <TemplateDir>/<theme>.css
//  5. Marp built-in themes: default, gaia, uncover
//
// Resolution order when slides.theme is unset:
//  1. src/<target>/slides.css
//  2. <TemplateDir>/slides.css
//  3. Marp default theme (empty resolution)
func ResolveTheme(ms *manuscript.Manuscript) (ThemeResolution, error) {
	theme := strings.TrimSpace(ms.Meta.Slides.Theme)
	if theme != "" {
		cssName := theme
		if !strings.HasSuffix(cssName, ".css") {
			cssName += ".css"
		}
		candidates := []string{
			filepath.Join(ms.TargetDir, cssName),
			filepath.Join(ms.TargetDir, theme, slidesCSSFileName),
			filepath.Join(ms.Root, "templates", theme, slidesCSSFileName),
		}
		if ms.TemplateDir != "" {
			candidates = append(candidates, filepath.Join(ms.TemplateDir, cssName))
		}
		for _, c := range candidates {
			if isRegularFile(c) {
				return ThemeResolution{CSSPath: c}, nil
			}
		}
		if slices.Contains(builtinMarpThemes, theme) {
			return ThemeResolution{BuiltinName: theme}, nil
		}
		return ThemeResolution{}, fmt.Errorf("slides theme %q not found in target or templates", theme)
	}

	defaults := []string{
		filepath.Join(ms.TargetDir, slidesCSSFileName),
	}
	if ms.TemplateDir != "" {
		defaults = append(defaults, filepath.Join(ms.TemplateDir, slidesCSSFileName))
	}
	for _, c := range defaults {
		if isRegularFile(c) {
			return ThemeResolution{CSSPath: c}, nil
		}
	}

	return ThemeResolution{}, nil
}

// StagedThemePath returns the path to .lumina/slides/theme.css if staged, or "".
func StagedThemePath(ms *manuscript.Manuscript) string {
	p := filepath.Join(ms.LuminaSlidesDir(), stagedThemeFile)
	if isRegularFile(p) {
		return p
	}
	return ""
}

// EnsureFrontmatterTheme ensures Marp frontmatter declares `theme: <themeName>`
// when a built-in theme is configured via metadata.yaml and not already set in
// slides.md frontmatter.
func EnsureFrontmatterTheme(src, themeName string) string {
	if themeName == "" {
		return src
	}

	fm, body, hasFM := SplitFrontmatter(src)
	if !hasFM {
		return fmt.Sprintf("---\nmarp: true\ntheme: %s\n---\n\n%s", themeName, src)
	}

	for _, line := range strings.Split(fm, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "theme:") {
			return src
		}
	}

	// Insert theme line immediately before the closing delimiter line.
	closingIdx := strings.LastIndex(fm, "\n---")
	if closingIdx == -1 {
		closingIdx = strings.LastIndex(fm, "\n...")
	}
	if closingIdx == -1 {
		return src
	}
	return fm[:closingIdx+1] + "theme: " + themeName + "\n" + fm[closingIdx+1:] + body
}

func isRegularFile(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}
