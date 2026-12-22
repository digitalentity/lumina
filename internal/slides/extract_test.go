package slides

import (
	"reflect"
	"testing"
)

func TestSplitFrontmatter(t *testing.T) {
	t.Run("with frontmatter", func(t *testing.T) {
		src := "---\nmarp: true\ntheme: default\n---\n\n# Slide 1\n"
		fm, body, ok := SplitFrontmatter(src)
		if !ok {
			t.Fatalf("expected hasFrontmatter=true")
		}
		if fm != "---\nmarp: true\ntheme: default\n---\n" {
			t.Errorf("unexpected frontmatter: %q", fm)
		}
		if body != "\n# Slide 1\n" {
			t.Errorf("unexpected body: %q", body)
		}
		if fm+body != src {
			t.Errorf("round-trip mismatch")
		}
	})

	t.Run("without frontmatter", func(t *testing.T) {
		src := "# Slide 1\n\n---\n\n# Slide 2\n"
		fm, body, ok := SplitFrontmatter(src)
		if ok {
			t.Fatalf("expected hasFrontmatter=false")
		}
		if fm != "" || body != src {
			t.Errorf("unexpected split: fm=%q body=%q", fm, body)
		}
	})
}

func TestInterpolateMetadata(t *testing.T) {
	rawMeta := map[string]any{
		"title":    "Neural Architecture Search",
		"subtitle": "A Survey",
		"author": []any{
			map[string]any{"name": "Alice Smith"},
			map[string]any{"name": "Bob Jones"},
		},
		"date": "2026-12-22",
	}

	src := `---
marp: true
header: "{{title}}"
---

# {{title}}
## {{subtitle}}

{{author}} — {{date}}

` + "```markdown\n{{title}}\n```" + `

Inline ` + "`{{author}}`" + ` stays literal.
`

	got := InterpolateMetadata(src, rawMeta)
	want := `---
marp: true
header: "Neural Architecture Search"
---

# Neural Architecture Search
## A Survey

Alice Smith, Bob Jones — 2026-12-22

` + "```markdown\n{{title}}\n```" + `

Inline ` + "`{{author}}`" + ` stays literal.
`
	if got != want {
		t.Errorf("InterpolateMetadata mismatch:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestExtractTokens(t *testing.T) {
	body := `<!-- _class: lead -->
<!-- speaker note: @ignoredNote -->
<style>
@import url('https://example.com/font.css');
@media print { .foo { color: red; } }
</style>

# Results [@smith2024; @jones2025]

As @doe2023 showed, +LLM and +LLMs improve recall.
Not an email: alice.smith@example.com.
Not a crossref: [@fig:arch] and @sec:intro.
Not a link: [email @foo](mailto:foo@bar.com).
Not a list bullet:
+ item one

<div class="card">
  Inside raw HTML: [see @vaswani2017, p. 3] and +API.
</div>

` + "```go\n// [@inCode] +LLM\n```" + `

Inline ` + "`[@inlineCode] +API`" + ` and math $@mathKey +LLM$ and $$@displayMath$$.
`

	acronyms := map[string]bool{
		"LLM": true,
		"API": true,
	}

	tokens := ExtractTokens(body, acronyms)

	type summary struct {
		kind TokenKind
		raw  string
	}
	got := make([]summary, 0, len(tokens))
	for _, tok := range tokens {
		if body[tok.Start:tok.End] != tok.Raw {
			t.Errorf("token %d slice mismatch: body[%d:%d]=%q, raw=%q", tok.ID, tok.Start, tok.End, body[tok.Start:tok.End], tok.Raw)
		}
		got = append(got, summary{kind: tok.Kind, raw: tok.Raw})
	}

	want := []summary{
		{kind: TokenCitation, raw: "[@smith2024; @jones2025]"},
		{kind: TokenCitation, raw: "@doe2023"},
		{kind: TokenAcronym, raw: "+LLM"},
		{kind: TokenAcronym, raw: "+LLMs"},
		{kind: TokenCitation, raw: "[see @vaswani2017, p. 3]"},
		{kind: TokenAcronym, raw: "+API"},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("ExtractTokens mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}
}
