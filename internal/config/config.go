// Package config parses lumina.yaml and metadata.yaml.
package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Renderer names accepted in mermaid.renderer.
const (
	MermaidRendererMerman = "merman"
	MermaidRendererMmdc   = "mmdc"
)

// DefaultMermaidRenderer is used when mermaid.renderer is absent or empty.
const DefaultMermaidRenderer = MermaidRendererMerman

// MermaidRenderers lists valid renderer names in documentation order.
var MermaidRenderers = []string{MermaidRendererMerman, MermaidRendererMmdc}

// MermaidConfig holds the target's mermaid: map.
type MermaidConfig struct {
	Renderer string // always one of MermaidRenderers after LoadMetadata
	Explicit bool   // true if mermaid.renderer was explicitly specified in metadata.yaml
}

// Config represents tool-specific configurations from lumina.yaml.
type Config struct {
	PDFEngine  string     `yaml:"pdf-engine"`
	Formats    []string   `yaml:"formats"`
	Runner     string     `yaml:"runner"`
	ToolsImage string     `yaml:"tools-image"`
	Text       TextConfig `yaml:"text"`
}

// TextConfig holds config scoped to `lumina text` subcommands. It is the
// first nested config block in lumina.yaml, and the template other
// command-scoped config (future text.lint.*, etc.) can follow.
type TextConfig struct {
	Detect DetectConfig `yaml:"detect"`
}

// DetectConfig holds config for `lumina text detect`.
type DetectConfig struct {
	Threshold     int      `yaml:"threshold"`
	IgnorePhrases []string `yaml:"ignore_phrases"`
}

// defaultDetectThreshold matches aidetect.DefaultThreshold; kept as a local
// constant so internal/config, a leaf package, need not import aidetect.
const defaultDetectThreshold = 60

// LuminaMetadata contains custom metadata processed by lumina itself.
type LuminaMetadata struct {
	WordLimit int           `yaml:"wordlimit"`
	Output    string        `yaml:"output"`
	Template  string        `yaml:"template"`
	Sources   []string      `yaml:"sources"`
	Mermaid   MermaidConfig `yaml:"mermaid"`
}

// LoadConfig reads lumina.yaml from root. If file doesn't exist, returns default Config.
func LoadConfig(root string) (Config, error) {
	if err := LoadEnv(root); err != nil {
		return Config{}, err
	}

	defaultCfg := Config{
		PDFEngine:  "xelatex",
		Formats:    []string{"pdf", "docx", "tex", "zip", "epub"},
		Runner:     "host",
		ToolsImage: "lumina-tools:latest",
		Text: TextConfig{
			Detect: DetectConfig{
				Threshold:     defaultDetectThreshold,
				IgnorePhrases: []string{},
			},
		},
	}

	path := root + "/lumina.yaml"
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return defaultCfg, nil
		}
		return Config{}, err
	}
	defer file.Close()

	var cfg Config
	dec := yaml.NewDecoder(file)
	if err := dec.Decode(&cfg); err != nil {
		if err == io.EOF {
			return defaultCfg, nil
		}
		return Config{}, err
	}

	// Apply defaults for empty settings
	if cfg.PDFEngine == "" {
		cfg.PDFEngine = defaultCfg.PDFEngine
	}
	if len(cfg.Formats) == 0 {
		cfg.Formats = defaultCfg.Formats
	}
	if cfg.Runner == "" {
		cfg.Runner = defaultCfg.Runner
	}
	if cfg.ToolsImage == "" {
		cfg.ToolsImage = defaultCfg.ToolsImage
	}
	if cfg.Text.Detect.Threshold == 0 {
		cfg.Text.Detect.Threshold = defaultCfg.Text.Detect.Threshold
	}
	if cfg.Text.Detect.IgnorePhrases == nil {
		cfg.Text.Detect.IgnorePhrases = defaultCfg.Text.Detect.IgnorePhrases
	}

	return cfg, nil
}

// LoadMetadata parses metadata.yaml, extracts Lumina-specific fields, and
// returns the extracted LuminaMetadata and a map of the remaining metadata
// destined for pandoc.
//
// acronyms is not a Lumina-specific key: it is consumed by the pandoc-acro
// filter at build time, not by lumina itself. Lumina only reshapes it from
// the author-facing `KEY: "definition"` form into pandoc-acro's
// `KEY: {short: KEY, long: "definition"}` schema before forwarding it.
func LoadMetadata(dirOrPath string) (LuminaMetadata, map[string]any, error) {
	path := dirOrPath
	if fi, err := os.Stat(path); err == nil && fi.IsDir() {
		path = filepath.Join(path, "metadata.yaml")
	} else if filepath.Ext(path) == "" {
		path = filepath.Join(path, "metadata.yaml")
	}
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return LuminaMetadata{Mermaid: MermaidConfig{Renderer: DefaultMermaidRenderer}}, map[string]any{}, nil
		}
		return LuminaMetadata{}, nil, err
	}
	defer file.Close()

	var raw map[string]any
	dec := yaml.NewDecoder(file)
	if err := dec.Decode(&raw); err != nil {
		if err == io.EOF {
			return LuminaMetadata{Mermaid: MermaidConfig{Renderer: DefaultMermaidRenderer}}, map[string]any{}, nil
		}
		return LuminaMetadata{}, nil, err
	}

	meta := LuminaMetadata{
		Mermaid: MermaidConfig{
			Renderer: DefaultMermaidRenderer,
		},
	}

	// Extract and parse wordlimit if present.
	if val, ok := raw["wordlimit"]; ok {
		if limit, ok := asInt(val); ok {
			meta.WordLimit = limit
		}
		delete(raw, "wordlimit")
	}

	// Extract and parse output if present.
	if val, ok := raw["output"]; ok {
		if s, ok := val.(string); ok {
			meta.Output = s
		}
		delete(raw, "output")
	}

	// Extract and parse template if present.
	if val, ok := raw["template"]; ok {
		if s, ok := val.(string); ok {
			meta.Template = s
		}
		delete(raw, "template")
	}

	// Extract and parse sources if present (single glob string or list of glob strings).
	if val, ok := raw["sources"]; ok {
		delete(raw, "sources")
		if val != nil {
			sources, err := parseStringOrSlice(val, "metadata.yaml: sources")
			if err != nil {
				return LuminaMetadata{}, nil, err
			}
			meta.Sources = sources
		}
	}

	// Extract, validate, and parse mermaid if present.
	if val, ok := raw["mermaid"]; ok {
		delete(raw, "mermaid")
		if val != nil {
			var m map[string]any
			switch typed := val.(type) {
			case map[string]any:
				m = typed
			case map[any]any:
				m = make(map[string]any, len(typed))
				for k, v := range typed {
					m[fmt.Sprint(k)] = v
				}
			default:
				return LuminaMetadata{}, nil, errors.New("metadata.yaml: mermaid: must be a map")
			}

			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if k != "renderer" {
					return LuminaMetadata{}, nil, fmt.Errorf("metadata.yaml: mermaid: unknown key %q", k)
				}
				rv := m[k]
				if rv == nil {
					meta.Mermaid.Renderer = DefaultMermaidRenderer
					continue
				}
				s, ok := rv.(string)
				if !ok {
					return LuminaMetadata{}, nil, errors.New("metadata.yaml: mermaid.renderer: must be a string")
				}
				if s == "" {
					meta.Mermaid.Renderer = DefaultMermaidRenderer
					continue
				}
				if !slices.Contains(MermaidRenderers, s) {
					return LuminaMetadata{}, nil, fmt.Errorf("metadata.yaml: mermaid.renderer: unknown renderer %q (want %s)", s, strings.Join(MermaidRenderers, ", "))
				}
				meta.Mermaid.Renderer = s
				meta.Mermaid.Explicit = true
			}
		}
	}

	// Reshape acronyms for pandoc-acro, if present. Left as-is if it
	// doesn't match the expected `KEY: "definition"` shape.
	if val, ok := raw["acronyms"]; ok {
		if acrMap, ok := val.(map[string]any); ok {
			raw["acronyms"] = acroSchema(acrMap)
		}
	}

	return meta, raw, nil
}

// acroSchema converts a `KEY: "definition"` map into pandoc-acro's expected
// `KEY: {short: KEY, long: "definition"}` schema. Entries already in map
// form (e.g. hand-written with short/long/plural fields) pass through
// unchanged.
func acroSchema(acrMap map[string]any) map[string]any {
	out := make(map[string]any, len(acrMap))
	for k, v := range acrMap {
		if definition, ok := v.(string); ok {
			out[k] = map[string]any{"short": k, "long": definition}
			continue
		}
		out[k] = v
	}
	return out
}

// asInt converts a YAML-decoded numeric scalar to int. yaml.v3 decodes
// plain integers into interface{} as int, but falls back to int64 or
// uint64 for values that don't fit in int on some platforms, so all three
// need to be handled.
func asInt(val any) (int, bool) {
	switch v := val.(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case uint64:
		return int(v), true
	default:
		return 0, false
	}
}

// parseStringOrSlice parses a YAML value that may be a single string or a list
// of strings, returning trimmed non-empty entries.
func parseStringOrSlice(val any, field string) ([]string, error) {
	switch v := val.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return nil, nil
		}
		return []string{trimmed}, nil
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%s: expected string entry, got %T", field, item)
			}
			trimmed := strings.TrimSpace(s)
			if trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%s: expected a string or a list of strings, got %T", field, val)
	}
}
