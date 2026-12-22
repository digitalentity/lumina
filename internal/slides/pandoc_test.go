package slides

import (
	"strings"
	"testing"
)

func TestBuildSyntheticDoc(t *testing.T) {
	tokens := []Token{
		{ID: 0, Kind: TokenCitation, Raw: "[@smith2024]"},
		{ID: 1, Kind: TokenAcronym, Raw: "+LLM"},
	}
	got := BuildSyntheticDoc(tokens)
	for _, want := range []string{
		`::: {.lumina-tok data-id="0"}`,
		`[@smith2024]`,
		`::: {.lumina-tok data-id="1"}`,
		`+LLM`,
		`::: {#refs}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("synthetic doc missing %q:\n%s", want, got)
		}
	}
}

func TestParsePandocOutputAndSplice(t *testing.T) {
	pandocHTML := `
<div class="lumina-tok" data-id="0">
<p><span class="citation" data-cites="smith2024">(Smith, 2024)</span></p>
</div>
<div class="lumina-tok" data-id="1">
<p>Large Language Model (LLM)</p>
</div>
<div id="refs" class="references csl-bib-body hanging-indent" role="list">
<div id="ref-smith2024" class="csl-entry" role="listitem">
Smith, A. (2024). <em>Great Paper</em>.
</div>
<div id="ref-jones2025" class="csl-entry" role="listitem">
Jones, B. (2025). <em>Another Paper</em>.
</div>
</div>
`
	resolved, refs, err := ParsePandocOutput([]byte(pandocHTML), 2)
	if err != nil {
		t.Fatalf("ParsePandocOutput failed: %v", err)
	}
	if got := resolved[0]; got != `<span class="citation" data-cites="smith2024">(Smith, 2024)</span>` {
		t.Errorf("resolved[0] = %q", got)
	}
	if got := resolved[1]; got != "Large Language Model (LLM)" {
		t.Errorf("resolved[1] = %q", got)
	}
	if len(refs) != 2 {
		t.Fatalf("expected 2 ref entries, got %d: %v", len(refs), refs)
	}

	body := "See [@smith2024] for +LLM details."
	tokens := ExtractTokens(body, map[string]bool{"LLM": true})
	spliced := SpliceTokens(body, tokens, resolved)
	want := `See <span class="citation" data-cites="smith2024">(Smith, 2024)</span> for Large Language Model (LLM) details.`
	if spliced != want {
		t.Errorf("SpliceTokens mismatch:\ngot:  %q\nwant: %q", spliced, want)
	}
}

func TestInjectReferences(t *testing.T) {
	entries := []string{
		`<div class="csl-entry">Ref 1</div>`,
		`<div class="csl-entry">Ref 2</div>`,
		`<div class="csl-entry">Ref 3</div>`,
	}

	t.Run("auto-append single slide", func(t *testing.T) {
		got := InjectReferences("# Slide 1\n", entries[:2], 8)
		if !strings.Contains(got, "---\n\n## References\n\n<div class=\"references csl-bib-body\">") {
			t.Errorf("unexpected output:\n%s", got)
		}
		if strings.Contains(got, "(1/") {
			t.Errorf("single page should not have pagination suffix:\n%s", got)
		}
	})

	t.Run("auto-append paginated slides", func(t *testing.T) {
		got := InjectReferences("# Slide 1\n", entries, 2)
		if !strings.Contains(got, "## References (1/2)") || !strings.Contains(got, "## References (2/2)") {
			t.Errorf("expected 2 paginated reference slides:\n%s", got)
		}
	})

	t.Run("placeholder before backup slides with pagination", func(t *testing.T) {
		body := "# Main\n\n---\n\n## References\n\n<div id=\"refs\"></div>\n\n---\n\n## Backup\n"
		got := InjectReferences(body, entries, 2)
		ref2Idx := strings.Index(got, "## References (2/2)")
		backupIdx := strings.Index(got, "## Backup")
		if ref2Idx == -1 || backupIdx == -1 || ref2Idx > backupIdx {
			t.Errorf("expected paginated References (2/2) before Backup slide:\n%s", got)
		}
	})

	t.Run("refsPerSlide 0 disables pagination", func(t *testing.T) {
		got := InjectReferences("# Slide 1\n", entries, 0)
		if strings.Contains(got, "(1/") {
			t.Errorf("expected no pagination when refsPerSlide=0:\n%s", got)
		}
		if !strings.Contains(got, "Ref 1") || !strings.Contains(got, "Ref 3") {
			t.Errorf("expected all refs on single slide:\n%s", got)
		}
	})
}
