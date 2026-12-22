package slides

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbedHTMLAssets(t *testing.T) {
	dir := t.TempDir()
	figDir := filepath.Join(dir, "figures")
	if err := os.MkdirAll(figDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(figDir, "diag.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(figDir, "bg.png"), []byte{0x89, 0x50, 0x4e, 0x47}, 0644); err != nil {
		t.Fatal(err)
	}

	htmlPath := filepath.Join(dir, "deck.html")
	orig := `<html><body>
<img src="figures/diag.svg" width="400" alt="diag" />
<img src="https://example.com/remote.png" />
<figure style="background-image:url(&quot;figures/bg.png&quot;);"></figure>
<img src="../outside.png" />
</body></html>`
	if err := os.WriteFile(htmlPath, []byte(orig), 0644); err != nil {
		t.Fatal(err)
	}

	if err := EmbedHTMLAssets(htmlPath, dir); err != nil {
		t.Fatalf("EmbedHTMLAssets failed: %v", err)
	}

	gotBytes, err := os.ReadFile(htmlPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(gotBytes)

	if !strings.Contains(got, `src="data:image/svg+xml;base64,`) {
		t.Errorf("expected embedded svg data URI, got:\n%s", got)
	}
	if !strings.Contains(got, `url(&quot;data:image/png;base64,`) {
		t.Errorf("expected embedded png background data URI, got:\n%s", got)
	}
	if !strings.Contains(got, `src="https://example.com/remote.png"`) {
		t.Errorf("remote URL should remain untouched, got:\n%s", got)
	}
	if !strings.Contains(got, `src="../outside.png"`) {
		t.Errorf("escaping relative path should remain untouched, got:\n%s", got)
	}
}
