package preprocess

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"lumina/internal/config"
	"lumina/internal/manuscript"
)

func TestMermaidRenderersMatchConfig(t *testing.T) {
	if len(mermaidRenderers) != len(config.MermaidRenderers) {
		t.Fatalf("renderer count mismatch: got %d, want %d", len(mermaidRenderers), len(config.MermaidRenderers))
	}
	for _, name := range config.MermaidRenderers {
		if _, ok := mermaidRenderers[name]; !ok {
			t.Errorf("renderer %q in config.MermaidRenderers not found in mermaidRenderers", name)
		}
	}
}

func TestMermaidRenderersInDockerfile(t *testing.T) {
	dockerfileBytes, err := os.ReadFile(filepath.Join("..", "..", "Dockerfile"))
	if err != nil {
		t.Fatalf("failed to read Dockerfile: %v", err)
	}
	content := string(dockerfileBytes)

	for name, r := range mermaidRenderers {
		if !strings.Contains(content, r.tool) {
			t.Errorf("renderer %q tool %q not found in Dockerfile", name, r.tool)
		}
	}
}

func TestFindMermaidBlocks_HashKey(t *testing.T) {
	code := []byte("```mermaid\ngraph TD\n  A --> B\n```\n")

	_, mmdsMerman := FindMermaidBlocks(code, "/tmp/figures", "merman")
	_, mmdsMmdc := FindMermaidBlocks(code, "/tmp/figures", "mmdc")

	if len(mmdsMerman) != 1 || len(mmdsMmdc) != 1 {
		t.Fatalf("expected 1 diagram each, got %d and %d", len(mmdsMerman), len(mmdsMmdc))
	}

	hashMerman := filepath.Base(mmdsMerman[0].path)
	hashMmdc := filepath.Base(mmdsMmdc[0].path)

	if hashMerman == hashMmdc {
		t.Errorf("expected different cache hashes for different renderers, got %s for both", hashMerman)
	}

	// Default empty renderer uses merman
	_, mmdsDefault := FindMermaidBlocks(code, "/tmp/figures", "")
	if filepath.Base(mmdsDefault[0].path) != hashMerman {
		t.Errorf("expected empty renderer to match merman hash %s, got %s", hashMerman, filepath.Base(mmdsDefault[0].path))
	}
}

func TestRenderMermaid_Invocations(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "lumina-render-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	mock := &MockRunner{}
	code := []byte("graph TD\n  A --> B")
	outPNG := filepath.Join(tempDir, "out.png")

	// 1. Test merman invocation
	err = RenderMermaid(mock, "merman", code, outPNG, tempDir)
	if err != nil {
		t.Fatalf("RenderMermaid merman failed: %v", err)
	}
	if len(mock.Calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(mock.Calls))
	}
	mermanCall := mock.Calls[0]
	if mermanCall[0] != "merman-cli" || mermanCall[1] != "mmdc" {
		t.Errorf("expected merman-cli mmdc ..., got %v", mermanCall)
	}
	if !slices.Contains(mermanCall, "-q") {
		t.Errorf("expected -q flag in merman call: %v", mermanCall)
	}
	if slices.Contains(mermanCall, "-p") {
		t.Errorf("did not expect -p flag in merman call: %v", mermanCall)
	}

	// 2. Test mmdc invocation
	mock.Calls = nil
	err = RenderMermaid(mock, "mmdc", code, outPNG, tempDir)
	if err != nil {
		t.Fatalf("RenderMermaid mmdc failed: %v", err)
	}
	if len(mock.Calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(mock.Calls))
	}
	mmdcCall := mock.Calls[0]
	if mmdcCall[0] != "mmdc" {
		t.Errorf("expected mmdc ..., got %v", mmdcCall)
	}
	if !slices.Contains(mmdcCall, "-p") {
		t.Errorf("expected -p flag in mmdc call: %v", mmdcCall)
	}
	if slices.Contains(mmdcCall, "-q") {
		t.Errorf("did not expect -q flag in mmdc call: %v", mmdcCall)
	}

	// 3. Test unknown renderer
	err = RenderMermaid(mock, "unknown", code, outPNG, tempDir)
	if err == nil || !strings.Contains(err.Error(), `unknown mermaid renderer "unknown"`) {
		t.Errorf("expected unknown renderer error, got %v", err)
	}
}

type toolCheckFailRunner struct {
	MockRunner
	failTool string
}

func (r *toolCheckFailRunner) CheckPresent(tool string) error {
	if tool == r.failTool {
		return errors.New("tool executable not found on $PATH")
	}
	return nil
}

func TestPreprocess_ToolCheckErrors(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "lumina-toolcheck-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	targetDir := filepath.Join(tempDir, "src", "paper")
	_ = os.MkdirAll(targetDir, 0755)

	mPath := filepath.Join(targetDir, "manuscript.md")
	metaPath := filepath.Join(targetDir, "metadata.yaml")
	bibPath := filepath.Join(targetDir, "references.bib")

	mdContent := "```mermaid\ngraph TD\n  A --> B\n```\n"
	_ = os.WriteFile(mPath, []byte(mdContent), 0644)
	_ = os.WriteFile(bibPath, []byte(""), 0644)
	_ = os.MkdirAll(filepath.Join(targetDir, "figures"), 0755)

	// Case 1: default renderer missing
	_ = os.WriteFile(metaPath, []byte("title: Paper"), 0644)
	meta, rawMeta, err := config.LoadMetadata(targetDir)
	if err != nil {
		t.Fatalf("LoadMetadata failed: %v", err)
	}

	runner1 := &toolCheckFailRunner{failTool: "merman-cli"}
	ms1 := &manuscript.Manuscript{
		Root:        tempDir,
		ProjectRoot: tempDir,
		Target:      "paper",
		TargetDir:   targetDir,
		Source:      mPath,
		BibPath:     bibPath,
		FiguresDir:  filepath.Join(targetDir, "figures"),
		LuminaDir:   filepath.Join(tempDir, ".lumina"),
		BuildDir:    filepath.Join(tempDir, "build"),
		Stem:        "paper",
		Config:      config.Config{},
		Meta:        meta,
		RawMeta:     rawMeta,
		Runner:      runner1,
	}

	err = Run(ms1, Options{})
	expectedErr1 := `Mermaid renderer "merman" (default) requires merman-cli: tool executable not found on $PATH`
	if err == nil || err.Error() != expectedErr1 {
		t.Errorf("expected error %q, got %v", expectedErr1, err)
	}

	// Case 2: explicit renderer missing
	_ = os.WriteFile(metaPath, []byte("title: Paper\nmermaid:\n  renderer: mmdc\n"), 0644)
	meta2, rawMeta2, err := config.LoadMetadata(targetDir)
	if err != nil {
		t.Fatalf("LoadMetadata failed: %v", err)
	}

	runner2 := &toolCheckFailRunner{failTool: "mmdc"}
	ms2 := &manuscript.Manuscript{
		Root:        tempDir,
		ProjectRoot: tempDir,
		Target:      "paper",
		TargetDir:   targetDir,
		Source:      mPath,
		BibPath:     bibPath,
		FiguresDir:  filepath.Join(targetDir, "figures"),
		LuminaDir:   filepath.Join(tempDir, ".lumina"),
		BuildDir:    filepath.Join(tempDir, "build"),
		Stem:        "paper",
		Config:      config.Config{},
		Meta:        meta2,
		RawMeta:     rawMeta2,
		Runner:      runner2,
	}

	err = Run(ms2, Options{})
	expectedErr2 := `Mermaid renderer "mmdc" (mermaid.renderer in src/paper/metadata.yaml) requires mmdc: tool executable not found on $PATH`
	if err == nil || err.Error() != expectedErr2 {
		t.Errorf("expected error %q, got %v", expectedErr2, err)
	}

	// Case 3: cached blocks skip tool check
	// Prime the cache
	cacheDir := filepath.Join(tempDir, ".lumina", "figures")
	_ = os.MkdirAll(cacheDir, 0755)
	_, mmds := FindMermaidBlocks([]byte(mdContent), cacheDir, "mmdc")
	if len(mmds) != 1 {
		t.Fatalf("expected 1 mmd, got %d", len(mmds))
	}
	cacheFile := filepath.Join(cacheDir, filepath.Base(mmds[0].path))
	_ = os.WriteFile(cacheFile, []byte("fake cached png"), 0644)

	// Now run with runner2 (where mmdc check fails). Because cache is hit, tool check must not be called!
	err = Run(ms2, Options{})
	if err != nil {
		t.Errorf("expected cached run to succeed even if tool is missing, got: %v", err)
	}
}
