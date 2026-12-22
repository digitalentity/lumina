package preprocess

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	gast "github.com/yuin/goldmark/ast"
	gtext "github.com/yuin/goldmark/text"
	"lumina/internal/config"
	"lumina/internal/logx"
	"lumina/internal/manuscript"
	"lumina/internal/runner"
)

// mermaidRenderer describes how to invoke one renderer through the Runner.
type mermaidRenderer struct {
	tool      string
	args      func(in, out, cfg, pup string) []string
	puppeteer bool
}

var mermaidRenderers = map[string]mermaidRenderer{
	config.MermaidRendererMerman: {
		tool: "merman-cli",
		args: func(in, out, cfg, _ string) []string {
			return []string{
				"mmdc",
				"-i", in,
				"-o", out,
				"-s", "3",
				"-b", "white",
				"-c", cfg,
				"-q",
			}
		},
		puppeteer: false,
	},
	config.MermaidRendererMmdc: {
		tool: "mmdc",
		args: func(in, out, cfg, pup string) []string {
			return []string{
				"-i", in,
				"-o", out,
				"-s", "3",
				"-b", "white",
				"-c", cfg,
				"-p", pup,
			}
		},
		puppeteer: true,
	},
}

type mermaidConfig struct {
	Theme          string            `json:"theme"`
	ThemeVariables map[string]string `json:"themeVariables"`
}

func mermaidConfigJSON() ([]byte, error) {
	return json.Marshal(mermaidConfig{
		Theme: "neutral",
		ThemeVariables: map[string]string{
			"background":       "#ffffff",
			"primaryColor":     "#ffffff",
			"primaryTextColor": "#000000",
			"lineColor":        "#000000",
			"mainBkg":          "#ffffff",
			"nodeBorder":       "#000000",
			"actorBkg":         "#ffffff",
			"actorBorder":      "#000000",
			"noteBkgColor":     "#ffffff",
			"noteBorderColor":  "#000000",
		},
	})
}

type mmdToRender struct {
	code []byte
	path string
}

// FindMermaidBlocks parses the Goldmark AST and extracts Mermaid blocks
// along with their code, cache path, and target replacement range.
func FindMermaidBlocks(content []byte, figuresDir, renderer string) ([]replacement, []mmdToRender) {
	if renderer == "" {
		renderer = config.DefaultMermaidRenderer
	}
	doc := goldmark.DefaultParser().Parse(gtext.NewReader(content))
	var replacements []replacement
	var mmdsToRender []mmdToRender

	_ = gast.Walk(doc, func(n gast.Node, entering bool) (gast.WalkStatus, error) {
		if !entering {
			return gast.WalkContinue, nil
		}

		if fcb, ok := n.(*gast.FencedCodeBlock); ok {
			if string(fcb.Language(content)) == "mermaid" {
				lines := fcb.Lines()
				if lines.Len() > 0 {
					contentStart := lines.At(0).Start
					contentEnd := lines.At(lines.Len() - 1).Stop
					blkStart := lineStart(content, contentStart)
					blkEnd := extendThroughClosingFence(content, contentEnd)
					code := bytes.TrimSpace(lines.Value(content))

					h := sha256.New()
					h.Write([]byte(renderer))
					h.Write([]byte{0x00})
					h.Write(code)
					sha := hex.EncodeToString(h.Sum(nil))[:16]
					pngFilename := fmt.Sprintf("mermaid-%s.png", sha)
					pngPath := filepath.Join(figuresDir, pngFilename)

					replacements = append(replacements, replacement{
						start: blkStart,
						end:   blkEnd,
						text:  fmt.Sprintf("\n![Mermaid Diagram](figures/%s)\n", pngFilename),
					})

					mmdsToRender = append(mmdsToRender, mmdToRender{
						code: code,
						path: pngPath,
					})
				}
				return gast.WalkSkipChildren, nil
			}
		}
		return gast.WalkContinue, nil
	})

	return replacements, mmdsToRender
}

// RenderMermaid renders code to pngPath with the named renderer using temp files
// stored in the manuscript's .lumina directory so they are accessible inside Docker containers.
func RenderMermaid(run runner.Runner, renderer string, code []byte, pngPath, luminaDir string) error {
	r, ok := mermaidRenderers[renderer]
	if !ok {
		return fmt.Errorf("unknown mermaid renderer %q", renderer)
	}

	cfgJSON, err := mermaidConfigJSON()
	if err != nil {
		return err
	}

	// Create temp files in .lumina directory so DockerRunner can rewrite their paths
	mmdFile, err := os.CreateTemp(luminaDir, "mermaid-*.mmd")
	if err != nil {
		return err
	}
	defer os.Remove(mmdFile.Name())
	if _, err := mmdFile.Write(code); err != nil {
		_ = mmdFile.Close()
		return err
	}
	_ = mmdFile.Close()

	cfgFile, err := os.CreateTemp(luminaDir, "mermaid-config-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(cfgFile.Name())
	if _, err := cfgFile.Write(cfgJSON); err != nil {
		_ = cfgFile.Close()
		return err
	}
	_ = cfgFile.Close()

	var pupPath string
	if r.puppeteer {
		pupFile, err := os.CreateTemp(luminaDir, "mermaid-puppeteer-*.json")
		if err != nil {
			return err
		}
		defer os.Remove(pupFile.Name())
		if _, err := pupFile.Write([]byte(`{"args":["--no-sandbox","--disable-setuid-sandbox"]}`)); err != nil {
			_ = pupFile.Close()
			return err
		}
		_ = pupFile.Close()
		pupPath = pupFile.Name()
	}

	args := r.args(mmdFile.Name(), pngPath, cfgFile.Name(), pupPath)
	if err := run.Run(r.tool, args, "."); err != nil {
		diagName := strings.TrimSuffix(filepath.Base(pngPath), ".png")
		return fmt.Errorf("render Mermaid diagram %s with %s: %w", diagName, renderer, err)
	}
	return nil
}

func lineStart(source []byte, pos int) int {
	if pos == 0 {
		return 0
	}
	if idx := bytes.LastIndexByte(source[:pos-1], '\n'); idx != -1 {
		return idx + 1
	}
	return 0
}

func extendThroughClosingFence(source []byte, pos int) int {
	if pos >= len(source) {
		return pos
	}
	end := pos + bytes.IndexByte(source[pos:], '\n')
	if end < pos {
		end = len(source)
	}
	trimmed := bytes.TrimSpace(source[pos:end])
	if len(trimmed) < 3 {
		return pos
	}
	for _, c := range trimmed {
		if c != '`' && c != '~' {
			return pos
		}
	}
	return end
}

// ProcessMermaid finds Mermaid code blocks in content, renders any uncached
// diagrams into <ms.LuminaDir>/figures/ (or re-renders when force is true),
// copies them into figuresDir, and returns content with Mermaid blocks replaced
// by Markdown image links pointing to figures/mermaid-<hash>.png.
func ProcessMermaid(ms *manuscript.Manuscript, content []byte, figuresDir string, force bool) ([]byte, error) {
	renderer := ms.Meta.Mermaid.Renderer
	if renderer == "" {
		renderer = config.DefaultMermaidRenderer
	}

	rConfig, ok := mermaidRenderers[renderer]
	if !ok {
		return nil, fmt.Errorf("unknown mermaid renderer %q", renderer)
	}

	replacements, mmds := FindMermaidBlocks(content, figuresDir, renderer)
	if len(mmds) == 0 {
		return content, nil
	}

	persistentMermaidDir := filepath.Join(ms.LuminaDir, "figures")
	if err := os.MkdirAll(persistentMermaidDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create figures cache directory: %w", err)
	}
	if err := os.MkdirAll(figuresDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create intermediate figures directory: %w", err)
	}

	toolChecked := false
	checkTool := func() error {
		if toolChecked {
			return nil
		}
		if err := ms.Runner.CheckPresent(rConfig.tool); err != nil {
			source := "default"
			if ms.Meta.Mermaid.Explicit {
				if ms.Target != "" {
					source = fmt.Sprintf("mermaid.renderer in src/%s/metadata.yaml", ms.Target)
				} else {
					source = "mermaid.renderer in metadata.yaml"
				}
			}
			return fmt.Errorf("Mermaid renderer %q (%s) requires %s: %w", renderer, source, rConfig.tool, err)
		}
		toolChecked = true
		return nil
	}

	for _, mmd := range mmds {
		cachePath := filepath.Join(persistentMermaidDir, filepath.Base(mmd.path))
		_, statErr := os.Stat(cachePath)
		if os.IsNotExist(statErr) || force {
			if err := checkTool(); err != nil {
				return nil, err
			}
			logx.Step("rendering Mermaid diagram %s...", filepath.Base(mmd.path))
			if err := RenderMermaid(ms.Runner, renderer, mmd.code, cachePath, ms.LuminaDir); err != nil {
				return nil, err
			}
		} else {
			logx.Info("Mermaid diagram %s unchanged, using cache", filepath.Base(mmd.path))
		}
		if err := copyFile(cachePath, mmd.path); err != nil {
			return nil, fmt.Errorf("failed to stage Mermaid diagram: %w", err)
		}
	}

	sort.Slice(replacements, func(i, j int) bool {
		return replacements[i].start < replacements[j].start
	})

	var out bytes.Buffer
	prev := 0
	for _, r := range replacements {
		if r.start < prev {
			continue
		}
		out.Write(content[prev:r.start])
		out.WriteString(r.text)
		prev = r.end
	}
	out.Write(content[prev:])
	return out.Bytes(), nil
}
