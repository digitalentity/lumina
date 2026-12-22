package slides

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"lumina/internal/manuscript"
	"lumina/internal/pandoc"
)

const (
	pandocInFile  = "pandoc_in.md"
	pandocOutFile = "pandoc_out.html"
)

// BuildSyntheticDoc builds a minimal Pandoc Markdown document containing one
// numbered fenced div per extracted token in document order, plus a #refs div.
func BuildSyntheticDoc(tokens []Token) string {
	var b strings.Builder
	for _, tok := range tokens {
		b.WriteString("::: {.lumina-tok data-id=\"")
		b.WriteString(strconv.Itoa(tok.ID))
		b.WriteString("\"}\n")
		b.WriteString(tok.Raw)
		b.WriteString("\n:::\n\n")
	}
	b.WriteString("::: {#refs}\n:::\n")
	return b.String()
}

// ResolveWithPandoc runs Pandoc (--citeproc and optionally --filter pandoc-acro)
// on a synthetic document of extracted tokens, splices the resolved HTML back
// into body at exact byte offsets, and returns the updated body plus ordered
// CSL bibliography entry HTML snippets.
func ResolveWithPandoc(ms *manuscript.Manuscript, body string, tokens []Token) (string, []string, error) {
	if len(tokens) == 0 {
		return body, []string{}, nil
	}

	hasAcronym := false
	for _, tok := range tokens {
		if tok.Kind == TokenAcronym {
			hasAcronym = true
			break
		}
	}

	requiredTools := []string{"pandoc"}
	if hasAcronym {
		requiredTools = append(requiredTools, "pandoc-acro")
	}
	if err := pandoc.CheckPresent(ms.Runner, requiredTools...); err != nil {
		return "", nil, err
	}

	slidesDir := ms.LuminaSlidesDir()
	inPath := filepath.Join(slidesDir, pandocInFile)
	outPath := filepath.Join(slidesDir, pandocOutFile)

	synthetic := BuildSyntheticDoc(tokens)
	if err := os.WriteFile(inPath, []byte(synthetic), 0644); err != nil {
		return "", nil, fmt.Errorf("writing synthetic pandoc input: %w", err)
	}

	args := []string{"--metadata-file", "metadata.yaml"}
	if hasAcronym {
		args = append(args, "--filter", "pandoc-acro")
	}
	args = append(args, "--citeproc", "-t", "html5", "-o", pandocOutFile, pandocInFile)

	if err := ms.Runner.Run("pandoc", args, slidesDir); err != nil {
		return "", nil, fmt.Errorf("running pandoc slide pre-pass: %w", err)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		return "", nil, fmt.Errorf("reading pandoc slide output: %w", err)
	}

	resolved, refEntries, err := ParsePandocOutput(outBytes, len(tokens))
	if err != nil {
		return "", nil, err
	}

	return SpliceTokens(body, tokens, resolved), refEntries, nil
}

// ParsePandocOutput parses Pandoc's HTML5 output for the synthetic document,
// returning a map of token ID -> resolved inline HTML and the ordered slice of
// rendered `<div class="csl-entry">...</div>` elements from `#refs`.
func ParsePandocOutput(htmlBytes []byte, expectedCount int) (map[int]string, []string, error) {
	doc, err := html.Parse(bytes.NewReader(htmlBytes))
	if err != nil {
		return nil, nil, fmt.Errorf("parsing pandoc html output: %w", err)
	}

	resolved := make(map[int]string, expectedCount)
	refEntries := []string{}

	var walk func(*html.Node) error
	walk = func(n *html.Node) error {
		if n.Type == html.ElementNode && n.Data == "div" {
			if hasClass(n, "lumina-tok") {
				idStr, ok := getAttr(n, "data-id")
				if !ok {
					return fmt.Errorf("slides: lumina-tok div missing data-id attribute")
				}
				id, err := strconv.Atoi(idStr)
				if err != nil {
					return fmt.Errorf("slides: invalid lumina-tok data-id %q: %w", idStr, err)
				}
				inner, err := extractTokenInnerHTML(n)
				if err != nil {
					return err
				}
				resolved[id] = inner
				return nil
			}
			if id, _ := getAttr(n, "id"); id == "refs" {
				if err := collectRefEntries(n, &refEntries); err != nil {
					return err
				}
				return nil
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if err := walk(c); err != nil {
				return err
			}
		}
		return nil
	}

	if err := walk(doc); err != nil {
		return nil, nil, err
	}

	if len(resolved) != expectedCount {
		return nil, nil, fmt.Errorf("slides: pandoc returned %d resolved tokens, expected %d", len(resolved), expectedCount)
	}

	return resolved, refEntries, nil
}

// SpliceTokens replaces each token's [Start, End) byte range in body with its
// resolved HTML string. Tokens must be sorted by Start and non-overlapping.
func SpliceTokens(body string, tokens []Token, resolved map[int]string) string {
	if len(tokens) == 0 {
		return body
	}

	var b strings.Builder
	b.Grow(len(body))
	cursor := 0
	for _, tok := range tokens {
		if tok.Start < cursor {
			continue
		}
		b.WriteString(body[cursor:tok.Start])
		if repl, ok := resolved[tok.ID]; ok {
			b.WriteString(repl)
		} else {
			b.WriteString(tok.Raw)
		}
		cursor = tok.End
	}
	b.WriteString(body[cursor:])
	return b.String()
}

func extractTokenInnerHTML(div *html.Node) (string, error) {
	// Pandoc wraps inline token content in a single <p>...</p> inside the div.
	// Unwrap that single <p> so inline citations/acronyms splice cleanly.
	var elemChildren []*html.Node
	for c := div.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode && strings.TrimSpace(c.Data) == "" {
			continue
		}
		elemChildren = append(elemChildren, c)
	}

	target := div
	if len(elemChildren) == 1 && elemChildren[0].Type == html.ElementNode && elemChildren[0].Data == "p" {
		target = elemChildren[0]
	}

	var buf bytes.Buffer
	for c := target.FirstChild; c != nil; c = c.NextSibling {
		if err := html.Render(&buf, c); err != nil {
			return "", fmt.Errorf("rendering token html: %w", err)
		}
	}
	return strings.TrimSpace(buf.String()), nil
}

func collectRefEntries(node *html.Node, out *[]string) error {
	for c := node.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == "div" && hasClass(c, "csl-entry") {
			var buf bytes.Buffer
			if err := html.Render(&buf, c); err != nil {
				return fmt.Errorf("rendering csl-entry html: %w", err)
			}
			*out = append(*out, strings.TrimSpace(buf.String()))
			continue
		}
		if err := collectRefEntries(c, out); err != nil {
			return err
		}
	}
	return nil
}

func getAttr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func hasClass(n *html.Node, class string) bool {
	val, ok := getAttr(n, "class")
	if !ok {
		return false
	}
	for _, f := range strings.Fields(val) {
		if f == class {
			return true
		}
	}
	return false
}
