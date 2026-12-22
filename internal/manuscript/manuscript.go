// Package manuscript resolves and validates the project and target context.
package manuscript

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"lumina/internal/config"
	"lumina/internal/runner"
)

// ErrNoTarget is returned when no target name is supplied.
var ErrNoTarget = errors.New("target name required")

// ErrNoManuscript is returned when no manuscript source files are found in the target directory.
var ErrNoManuscript = errors.New("no manuscript source found in target directory")

// ErrNoSlides is returned when no slides source file is found in the target directory.
var ErrNoSlides = errors.New("no slides source found in target directory")

// Manuscript represents the target manuscript and project context.
type Manuscript struct {
	Root         string   // Project root directory
	ProjectRoot  string   // Same as Root
	Target       string   // Target name
	TargetDir    string   // Path to src/<target>
	Source       string   // Path to primary source file (first entry in Sources)
	Sources      []string // Resolved absolute paths to manuscript source files in order
	SlidesSource string   // Resolved absolute path to slides.md (or ""), optional
	BibPath      string   // Path to src/<target>/references.bib
	FiguresDir   string   // Path to src/<target>/figures
	LuminaDir    string   // Path to .lumina
	BuildDir     string   // Path to build/
	Stem         string   // Output base filename (from Meta.Output or Target)
	TemplateDir  string   // Path to templates/<Meta.Template>, or "" if none
	CSLDir       string   // Path to csl/
	Config       config.Config
	Meta         config.LuminaMetadata
	RawMeta      map[string]any // metadata.yaml with lumina-specific keys stripped, ready for pandoc
	Runner       runner.Runner
}

// Load resolves the Manuscript for the given target from the current working directory.
func Load(target string) (*Manuscript, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return LoadFrom(cwd, target)
}

// LoadFrom resolves the Manuscript for target from the specified project root directory.
func LoadFrom(projectRoot, target string) (*Manuscript, error) {
	if strings.TrimSpace(target) == "" {
		return nil, ErrNoTarget
	}

	root := filepath.Clean(projectRoot)
	targetDir := filepath.Join(root, "src", target)

	cfg, err := config.LoadConfig(root)
	if err != nil {
		return nil, err
	}

	meta, rawMeta, err := config.LoadMetadata(targetDir)
	if err != nil {
		return nil, err
	}

	slidesSource, err := resolveSlidesSource(targetDir, meta.Slides.Source)
	if err != nil {
		return nil, err
	}

	sources, err := resolveSources(targetDir, meta.Sources)
	var source string
	if err != nil {
		if !errors.Is(err, ErrNoManuscript) || slidesSource == "" {
			return nil, err
		}
		sources = []string{}
	} else {
		source = sources[0]
	}

	stem := target
	if strings.TrimSpace(meta.Output) != "" {
		stem = strings.TrimSpace(meta.Output)
	}

	var templateDir string
	if strings.TrimSpace(meta.Template) != "" {
		tName := strings.TrimSpace(meta.Template)
		candidates := []string{
			filepath.Join(targetDir, tName),
			filepath.Join(targetDir, "templates", tName),
			filepath.Join(root, "templates", tName),
		}
		for _, c := range candidates {
			if fi, err := os.Stat(c); err == nil && fi.IsDir() {
				templateDir = c
				break
			}
		}
		if templateDir == "" {
			return nil, fmt.Errorf("template %q not found in target or project templates", meta.Template)
		}
	} else {
		candidates := []string{
			filepath.Join(targetDir, "templates"),
			filepath.Join(targetDir, "publish"),
			filepath.Join(root, "templates", target),
			filepath.Join(root, "templates", "default"),
		}
		for _, c := range candidates {
			if fi, err := os.Stat(c); err == nil && fi.IsDir() {
				templateDir = c
				break
			}
		}
	}

	run := runner.New(cfg, root)

	return &Manuscript{
		Root:         root,
		ProjectRoot:  root,
		Target:       target,
		TargetDir:    targetDir,
		Source:       source,
		Sources:      sources,
		SlidesSource: slidesSource,
		BibPath:      filepath.Join(targetDir, "references.bib"),
		FiguresDir:   filepath.Join(targetDir, "figures"),
		LuminaDir:    filepath.Join(root, ".lumina"),
		BuildDir:     filepath.Join(root, "build"),
		Stem:         stem,
		TemplateDir:  templateDir,
		CSLDir:       filepath.Join(root, "csl"),
		Config:       cfg,
		Meta:         meta,
		RawMeta:      rawMeta,
		Runner:       run,
	}, nil
}

// LuminaBuildDir returns the path to the intermediate build directory (.lumina/build).
func (m *Manuscript) LuminaBuildDir() string {
	return filepath.Join(m.LuminaDir, "build")
}

// IntermediateSource returns the path to the preprocessed manuscript.
func (m *Manuscript) IntermediateSource() string {
	return filepath.Join(m.LuminaBuildDir(), "manuscript.md")
}

// IntermediateMeta returns the path to the preprocessed metadata.yaml.
func (m *Manuscript) IntermediateMeta() string {
	return filepath.Join(m.LuminaBuildDir(), "metadata.yaml")
}

// BuildPath returns the path to the final build artifact with the given extension.
func (m *Manuscript) BuildPath(ext string) string {
	return filepath.Join(m.BuildDir, m.Stem+"."+ext)
}

// HasManuscript reports whether this target has manuscript source files.
func (m *Manuscript) HasManuscript() bool {
	return len(m.SourceFiles()) > 0
}

// HasSlides reports whether this target has a slides source file.
func (m *Manuscript) HasSlides() bool {
	return m.SlidesSource != ""
}

// ReadSlides reads the slides source file.
func (m *Manuscript) ReadSlides() ([]byte, error) {
	if m.SlidesSource == "" {
		return nil, ErrNoSlides
	}
	return os.ReadFile(m.SlidesSource)
}

// SlidesModTime returns the modification time of the slides source file.
func (m *Manuscript) SlidesModTime() (time.Time, error) {
	if m.SlidesSource == "" {
		return time.Time{}, ErrNoSlides
	}
	fi, err := os.Stat(m.SlidesSource)
	if err != nil {
		return time.Time{}, err
	}
	return fi.ModTime(), nil
}

// LuminaSlidesDir returns the path to the intermediate slides staging directory (.lumina/slides).
func (m *Manuscript) LuminaSlidesDir() string {
	return filepath.Join(m.LuminaDir, "slides")
}

// IntermediateSlides returns the path to the preprocessed slides source.
func (m *Manuscript) IntermediateSlides() string {
	return filepath.Join(m.LuminaSlidesDir(), "slides.md")
}

// IntermediateSlidesMeta returns the path to the preprocessed slides metadata.yaml.
func (m *Manuscript) IntermediateSlidesMeta() string {
	return filepath.Join(m.LuminaSlidesDir(), "metadata.yaml")
}

// SlidesBuildPath returns the path to the final slide build artifact with the given extension.
func (m *Manuscript) SlidesBuildPath(ext string) string {
	return filepath.Join(m.BuildDir, m.Stem+"_slides."+ext)
}

// SourceFiles returns all resolved absolute manuscript source paths in order.
// Falls back to Source when Sources is unset (e.g. in unit tests).
func (m *Manuscript) SourceFiles() []string {
	if len(m.Sources) > 0 {
		return m.Sources
	}
	if m.Source != "" {
		return []string{m.Source}
	}
	return []string{}
}

// RelSource returns the relative path from ProjectRoot to the primary source file.
func (m *Manuscript) RelSource() string {
	if m.Source != "" {
		return m.RelPath(m.Source)
	}
	return filepath.Join("src", m.Target, "manuscript.md")
}

// RelSources returns the relative paths from ProjectRoot for all source files in order.
func (m *Manuscript) RelSources() []string {
	files := m.SourceFiles()
	rels := make([]string, 0, len(files))
	for _, f := range files {
		rels = append(rels, m.RelPath(f))
	}
	return rels
}

// ReadSource reads and concatenates all manuscript source files in order.
// Single-file manuscripts are returned verbatim; multi-file manuscripts are
// joined with a blank line between files.
func (m *Manuscript) ReadSource() ([]byte, error) {
	files := m.SourceFiles()
	if len(files) == 0 {
		return nil, ErrNoManuscript
	}
	if len(files) == 1 {
		return os.ReadFile(files[0])
	}

	var buf bytes.Buffer
	for i, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("failed to read %s: %w", path, err)
		}
		if i > 0 {
			buf.WriteString("\n\n")
		}
		buf.Write(bytes.TrimRight(data, "\r\n"))
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

// SourceModTime returns the most recent modification time across all source files.
func (m *Manuscript) SourceModTime() (time.Time, error) {
	files := m.SourceFiles()
	if len(files) == 0 {
		return time.Time{}, ErrNoManuscript
	}

	var latest time.Time
	for _, path := range files {
		fi, err := os.Stat(path)
		if err != nil {
			return time.Time{}, err
		}
		if fi.ModTime().After(latest) {
			latest = fi.ModTime()
		}
	}
	return latest, nil
}

// resolveSources expands glob patterns (relative to targetDir) into an ordered,
// deduplicated list of regular file paths. When patterns is empty, it defaults
// to manuscript.md.
func resolveSources(targetDir string, patterns []string) ([]string, error) {
	if len(patterns) == 0 {
		defaultPath := filepath.Join(targetDir, "manuscript.md")
		if _, err := os.Stat(defaultPath); err != nil {
			if os.IsNotExist(err) {
				return nil, fmt.Errorf("%w: %s does not exist", ErrNoManuscript, defaultPath)
			}
			return nil, err
		}
		return []string{defaultPath}, nil
	}

	resolved := []string{}
	seen := map[string]bool{}

	for _, pattern := range patterns {
		if filepath.IsAbs(pattern) {
			return nil, fmt.Errorf("source pattern %q must be relative to target directory", pattern)
		}
		cleaned := filepath.Clean(pattern)
		if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("source pattern %q escapes target directory", pattern)
		}

		matches, err := filepath.Glob(filepath.Join(targetDir, pattern))
		if err != nil {
			return nil, fmt.Errorf("invalid source glob %q: %w", pattern, err)
		}
		sort.Strings(matches)

		for _, match := range matches {
			fi, err := os.Stat(match)
			if err != nil || fi.IsDir() {
				continue
			}
			if seen[match] {
				continue
			}
			seen[match] = true
			resolved = append(resolved, match)
		}
	}

	if len(resolved) == 0 {
		return nil, fmt.Errorf("%w: no files matched %v in %s", ErrNoManuscript, patterns, targetDir)
	}

	return resolved, nil
}

func resolveSlidesSource(targetDir, configured string) (string, error) {
	if configured != "" {
		path := filepath.Join(targetDir, configured)
		fi, err := os.Stat(path)
		if err != nil {
			if os.IsNotExist(err) {
				return "", fmt.Errorf("%w: %s does not exist", ErrNoSlides, path)
			}
			return "", err
		}
		if fi.IsDir() {
			return "", fmt.Errorf("%w: %s is a directory", ErrNoSlides, path)
		}
		return path, nil
	}

	defaultPath := filepath.Join(targetDir, "slides.md")
	fi, err := os.Stat(defaultPath)
	if err != nil || fi.IsDir() {
		return "", nil
	}
	return defaultPath, nil
}

// RelPath returns path p relative to ProjectRoot, or p if relative calculation fails.
func (m *Manuscript) RelPath(p string) string {
	rel, err := filepath.Rel(m.Root, p)
	if err != nil {
		return p
	}
	return rel
}

// StylesPath parses the .vale.ini file to determine the configured StylesPath.
// If not found or if the file does not exist, it defaults to the path ".lumina/styles".
// The returned path is always absolute.
func (m *Manuscript) StylesPath() string {
	defaultPath := filepath.Join(m.Root, ".lumina", "styles")

	// Try .vale.ini first, then vale.ini
	var configPath string
	if _, err := os.Stat(filepath.Join(m.Root, ".vale.ini")); err == nil {
		configPath = filepath.Join(m.Root, ".vale.ini")
	} else if _, err := os.Stat(filepath.Join(m.Root, "vale.ini")); err == nil {
		configPath = filepath.Join(m.Root, "vale.ini")
	} else {
		return defaultPath
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return defaultPath
	}

	// Simple line-by-line parsing to find StylesPath
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if idx := strings.Index(line, "="); idx != -1 {
			key := strings.TrimSpace(line[:idx])
			if strings.EqualFold(key, "StylesPath") {
				val := strings.TrimSpace(line[idx+1:])
				// Remove quotes if present
				val = strings.Trim(val, `"'`)
				if val == "" {
					return defaultPath
				}
				if filepath.IsAbs(val) {
					return filepath.Clean(val)
				}
				return filepath.Join(m.Root, val)
			}
		}
	}

	return defaultPath
}

// Vocabs parses the .vale.ini file to determine configured Vocab names.
// Returns a slice of vocabulary names, or nil if none configured.
func (m *Manuscript) Vocabs() []string {
	var configPath string
	if _, err := os.Stat(filepath.Join(m.Root, ".vale.ini")); err == nil {
		configPath = filepath.Join(m.Root, ".vale.ini")
	} else if _, err := os.Stat(filepath.Join(m.Root, "vale.ini")); err == nil {
		configPath = filepath.Join(m.Root, "vale.ini")
	} else {
		return nil
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil
	}

	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if idx := strings.Index(line, "="); idx != -1 {
			key := strings.TrimSpace(line[:idx])
			if strings.EqualFold(key, "Vocab") {
				val := strings.TrimSpace(line[idx+1:])
				val = strings.Trim(val, `"'`)
				if val == "" {
					return nil
				}
				parts := strings.Split(val, ",")
				var res []string
				for _, p := range parts {
					p = strings.TrimSpace(p)
					if p != "" {
						res = append(res, p)
					}
				}
				return res
			}
		}
	}

	return nil
}
