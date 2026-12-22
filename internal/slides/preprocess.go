package slides

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
	"lumina/internal/logx"
	"lumina/internal/manuscript"
	"lumina/internal/preprocess"
)

// PreprocessOptions controls slide preprocessing behavior.
type PreprocessOptions struct {
	Force bool // bypass staleness check and Mermaid PNG cache
}

// Preprocess stages slides.md, figures, metadata, CSL, bibliography, and theme
// into .lumina/slides/, runs Mermaid rendering and the surgical Pandoc pre-pass,
// and writes .lumina/slides/slides.md.
func Preprocess(ms *manuscript.Manuscript, opts PreprocessOptions) error {
	if !ms.HasSlides() {
		return manuscript.ErrNoSlides
	}

	stale, err := IsStale(ms)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if !stale && !opts.Force {
		return nil
	}

	themeRes, err := ResolveTheme(ms)
	if err != nil {
		return err
	}

	slidesDir := ms.LuminaSlidesDir()
	_ = os.RemoveAll(slidesDir)
	if err := os.MkdirAll(slidesDir, 0755); err != nil {
		return fmt.Errorf("creating slides staging directory: %w", err)
	}
	figuresDir := filepath.Join(slidesDir, "figures")
	if err := os.MkdirAll(figuresDir, 0755); err != nil {
		return fmt.Errorf("creating slides figures directory: %w", err)
	}

	// Stage metadata, CSL, bibliography, static figures, and custom theme CSS.
	if err := stageMetadataAndRefs(ms, slidesDir); err != nil {
		return err
	}
	if err := stageStaticFigures(ms, figuresDir); err != nil {
		return err
	}
	if themeRes.CSSPath != "" {
		dest := filepath.Join(slidesDir, stagedThemeFile)
		if err := copyFile(themeRes.CSSPath, dest); err != nil {
			return fmt.Errorf("staging slide theme css: %w", err)
		}
	}

	// 1. Read slides.md and interpolate metadata tokens ({{title}}, {{author}}, ...).
	rawBytes, err := ms.ReadSlides()
	if err != nil {
		return fmt.Errorf("reading slides source: %w", err)
	}
	content := InterpolateMetadata(string(rawBytes), ms.RawMeta)
	if themeRes.BuiltinName != "" {
		content = EnsureFrontmatterTheme(content, themeRes.BuiltinName)
	}

	// 2. Render Mermaid blocks (sharing persistent .lumina/figures/ cache).
	mmdOut, err := preprocess.ProcessMermaid(ms, []byte(content), figuresDir, opts.Force)
	if err != nil {
		return err
	}
	content = string(mmdOut)

	// 3. Split frontmatter so Pandoc extraction/splicing only touches the body.
	fm, body, _ := SplitFrontmatter(content)

	// 4. Surgical Pandoc pre-pass for citations & acronyms.
	acronymKeys := AcronymKeySet(ms.RawMeta)
	tokens := ExtractTokens(body, acronymKeys)
	if len(tokens) > 0 {
		logx.Step("resolving %d slide citation/acronym token(s) via Pandoc...", len(tokens))
		spliced, refEntries, err := ResolveWithPandoc(ms, body, tokens)
		if err != nil {
			return err
		}
		body = InjectReferences(spliced, refEntries, ms.Meta.Slides.EffectiveRefsPerSlide())
	} else {
		body = InjectReferences(body, nil, ms.Meta.Slides.EffectiveRefsPerSlide())
	}

	finalSlides := fm + body
	if err := os.WriteFile(ms.IntermediateSlides(), []byte(finalSlides), 0644); err != nil {
		return fmt.Errorf("writing preprocessed slides: %w", err)
	}

	targetMarker := filepath.Join(slidesDir, ".target")
	if err := os.WriteFile(targetMarker, []byte(ms.Target+"\n"), 0644); err != nil {
		return fmt.Errorf("writing slides target marker: %w", err)
	}

	logx.Success("preprocessed slides written to %s", ms.RelPath(ms.IntermediateSlides()))
	return nil
}

// IsStale reports whether .lumina/slides/ needs to be regenerated.
func IsStale(ms *manuscript.Manuscript) (bool, error) {
	if !ms.HasSlides() {
		return false, manuscript.ErrNoSlides
	}

	targetMarker := filepath.Join(ms.LuminaSlidesDir(), ".target")
	data, err := os.ReadFile(targetMarker)
	if err != nil {
		if os.IsNotExist(err) {
			return true, nil
		}
		return false, err
	}
	if strings.TrimSpace(string(data)) != ms.Target {
		return true, nil
	}

	destStat, err := os.Stat(ms.IntermediateSlides())
	if err != nil {
		if os.IsNotExist(err) {
			return true, nil
		}
		return false, err
	}
	if _, err := os.Stat(ms.IntermediateSlidesMeta()); err != nil {
		if os.IsNotExist(err) {
			return true, nil
		}
		return false, err
	}
	destTime := destStat.ModTime()

	slidesMod, err := ms.SlidesModTime()
	if err != nil {
		return false, err
	}
	if slidesMod.After(destTime) {
		return true, nil
	}

	checkFile := func(p string) bool {
		if p == "" {
			return false
		}
		if fi, err := os.Stat(p); err == nil && fi.ModTime().After(destTime) {
			return true
		}
		return false
	}

	if checkFile(filepath.Join(ms.TargetDir, "metadata.yaml")) {
		return true, nil
	}
	if checkFile(ms.BibPath) {
		return true, nil
	}

	if cslVal, ok := ms.RawMeta["csl"]; ok {
		if cslPath, ok := cslVal.(string); ok && cslPath != "" {
			if checkFile(resolveCSLPath(ms, cslPath)) {
				return true, nil
			}
		}
	}

	if themeRes, err := ResolveTheme(ms); err == nil {
		if themeRes.CSSPath != "" {
			if checkFile(themeRes.CSSPath) || !isRegularFile(filepath.Join(ms.LuminaSlidesDir(), stagedThemeFile)) {
				return true, nil
			}
		} else if isRegularFile(filepath.Join(ms.LuminaSlidesDir(), stagedThemeFile)) {
			return true, nil
		}
	}

	if files, err := os.ReadDir(ms.FiguresDir); err == nil {
		for _, f := range files {
			if f.IsDir() || f.Name() == ".gitkeep" {
				continue
			}
			info, err := f.Info()
			if err != nil {
				return false, err
			}
			if info.ModTime().After(destTime) {
				return true, nil
			}
		}
	}

	return false, nil
}

func stageMetadataAndRefs(ms *manuscript.Manuscript, slidesDir string) error {
	metaCopy := maps.Clone(ms.RawMeta)
	if metaCopy == nil {
		metaCopy = map[string]any{}
	}

	// Stage CSL if configured.
	if cslVal, ok := metaCopy["csl"]; ok {
		if cslPath, ok := cslVal.(string); ok && cslPath != "" {
			srcPath := resolveCSLPath(ms, cslPath)
			cslFilename := filepath.Base(cslPath)
			destPath := filepath.Join(slidesDir, cslFilename)
			if err := copyFile(srcPath, destPath); err != nil {
				return fmt.Errorf("staging CSL stylesheet: %w", err)
			}
			metaCopy["csl"] = cslFilename
		}
	}

	// Stage bibliography files if configured in metadata.yaml.
	if bibVal, ok := metaCopy["bibliography"]; ok {
		switch v := bibVal.(type) {
		case string:
			if v != "" {
				srcPath := resolveBibPath(ms, v)
				bibFilename := filepath.Base(v)
				destPath := filepath.Join(slidesDir, bibFilename)
				if err := copyFile(srcPath, destPath); err != nil && !os.IsNotExist(err) {
					return fmt.Errorf("staging bibliography: %w", err)
				}
				metaCopy["bibliography"] = bibFilename
			}
		case []any:
			newBibs := make([]any, len(v))
			for i, item := range v {
				if str, ok := item.(string); ok && str != "" {
					srcPath := resolveBibPath(ms, str)
					bibFilename := filepath.Base(str)
					destPath := filepath.Join(slidesDir, bibFilename)
					if err := copyFile(srcPath, destPath); err != nil && !os.IsNotExist(err) {
						return fmt.Errorf("staging bibliography: %w", err)
					}
					newBibs[i] = bibFilename
				} else {
					newBibs[i] = item
				}
			}
			metaCopy["bibliography"] = newBibs
		}
	}

	// Always stage default references.bib if present and wire it if bibliography wasn't set.
	bibDest := filepath.Join(slidesDir, "references.bib")
	if isRegularFile(ms.BibPath) {
		if !isRegularFile(bibDest) {
			if err := copyFile(ms.BibPath, bibDest); err != nil {
				return fmt.Errorf("staging references.bib: %w", err)
			}
		}
		if _, hasBib := metaCopy["bibliography"]; !hasBib {
			metaCopy["bibliography"] = "references.bib"
		}
	}

	metaBytes, err := yaml.Marshal(metaCopy)
	if err != nil {
		return fmt.Errorf("marshaling slide metadata: %w", err)
	}
	if err := os.WriteFile(ms.IntermediateSlidesMeta(), metaBytes, 0644); err != nil {
		return fmt.Errorf("writing slide metadata: %w", err)
	}
	return nil
}

func stageStaticFigures(ms *manuscript.Manuscript, figuresDir string) error {
	files, err := os.ReadDir(ms.FiguresDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, f := range files {
		if f.IsDir() || f.Name() == ".gitkeep" {
			continue
		}
		src := filepath.Join(ms.FiguresDir, f.Name())
		dest := filepath.Join(figuresDir, f.Name())
		if err := copyFile(src, dest); err != nil {
			return fmt.Errorf("staging figure %s: %w", f.Name(), err)
		}
	}
	return nil
}

func resolveCSLPath(ms *manuscript.Manuscript, cslPath string) string {
	if filepath.IsAbs(cslPath) {
		return cslPath
	}
	if isRegularFile(filepath.Join(ms.TargetDir, cslPath)) {
		return filepath.Join(ms.TargetDir, cslPath)
	}
	if isRegularFile(filepath.Join(ms.CSLDir, cslPath)) {
		return filepath.Join(ms.CSLDir, cslPath)
	}
	return filepath.Join(ms.Root, cslPath)
}

func resolveBibPath(ms *manuscript.Manuscript, bibPath string) string {
	if filepath.IsAbs(bibPath) {
		return bibPath
	}
	if isRegularFile(filepath.Join(ms.TargetDir, bibPath)) {
		return filepath.Join(ms.TargetDir, bibPath)
	}
	return filepath.Join(ms.Root, bibPath)
}

func copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}
