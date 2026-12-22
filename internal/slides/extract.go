package slides

import (
	"regexp"
	"sort"
	"strings"

	"lumina/internal/citations"
)

// TokenKind identifies the class of an extracted Pandoc-resolvable token.
type TokenKind int

const (
	TokenUnknown TokenKind = iota
	TokenCitation
	TokenAcronym
)

// Token records a Pandoc-resolvable span in the slide body.
type Token struct {
	ID    int
	Kind  TokenKind
	Start int    // inclusive byte offset in body
	End   int    // exclusive byte offset in body
	Raw   string // original text to pass to Pandoc
}

var (
	bracketedCitationRe = regexp.MustCompile(`\[[^\[\]\n]*@[a-zA-Z0-9_][^\]\n]*\]`)
	narrativeKeyRe      = regexp.MustCompile(`@([a-zA-Z0-9_](?:[a-zA-Z0-9_:\-./]*[a-zA-Z0-9_])?)`)
)

// ExtractTokens scans body in a single pass and returns all Pandoc-resolvable
// citations and (when acronymKeys is non-empty) pandoc-acro tokens in document
// order. Fenced code blocks, inline code spans, HTML comments, <style>/<script>
// blocks, and math spans are skipped, while raw HTML inner text is scanned.
func ExtractTokens(body string, acronymKeys map[string]bool) []Token {
	protected := ProtectedRanges(body)
	tokens := []Token{}

	scanGap := func(start, end int) {
		if start >= end {
			return
		}
		segment := body[start:end]
		taken := [][2]int{}

		// 1. Bracketed citations: [@key], [@a; @b], [see @a, p. 12], [-@a].
		for _, loc := range bracketedCitationRe.FindAllStringIndex(segment, -1) {
			bStart, bEnd := loc[0], loc[1]
			// Skip Markdown links like [label @foo](url) and protect their link text
			// from the narrative citation pass.
			if bEnd < len(segment) && segment[bEnd] == '(' {
				taken = append(taken, [2]int{bStart, bEnd})
				continue
			}
			// Skip if inside an HTML opening tag attribute.
			if isInsideHTMLTag(segment, bStart) {
				continue
			}
			raw := segment[bStart:bEnd]
			if !containsBibCitation(raw) {
				continue
			}
			tokens = append(tokens, Token{
				Kind:  TokenCitation,
				Start: start + bStart,
				End:   start + bEnd,
				Raw:   raw,
			})
			taken = append(taken, [2]int{bStart, bEnd})
		}

		// 2. Standalone narrative citations: @key.
		for _, loc := range narrativeKeyRe.FindAllStringSubmatchIndex(segment, -1) {
			mStart, mEnd := loc[0], loc[1]
			key := segment[loc[2]:loc[3]]
			if citations.IsCrossRef(key) {
				continue
			}
			if overlaps(taken, mStart, mEnd) {
				continue
			}
			if mStart > 0 && isInvalidNarrativePrev(segment[mStart-1]) {
				continue
			}
			if isInsideHTMLTag(segment, mStart) {
				continue
			}
			tokens = append(tokens, Token{
				Kind:  TokenCitation,
				Start: start + mStart,
				End:   start + mEnd,
				Raw:   segment[mStart:mEnd],
			})
			taken = append(taken, [2]int{mStart, mEnd})
		}

		// 3. Acronym tokens (+KEY, +KEYs, +KEYf, +KEYl, +KEYfs, +KEYls, ++KEY).
		if len(acronymKeys) > 0 {
			acroTokens := findAcronymTokens(segment, acronymKeys, taken)
			for _, tok := range acroTokens {
				tok.Start += start
				tok.End += start
				tokens = append(tokens, tok)
			}
		}
	}

	cursor := 0
	for _, r := range protected {
		if r[0] > cursor {
			scanGap(cursor, r[0])
		}
		if r[1] > cursor {
			cursor = r[1]
		}
	}
	if cursor < len(body) {
		scanGap(cursor, len(body))
	}

	sort.Slice(tokens, func(i, j int) bool {
		return tokens[i].Start < tokens[j].Start
	})
	for i := range tokens {
		tokens[i].ID = i
	}
	return tokens
}

// AcronymKeySet extracts the set of acronym keys from rawMeta["acronyms"].
func AcronymKeySet(rawMeta map[string]any) map[string]bool {
	keys := map[string]bool{}
	val, ok := rawMeta["acronyms"]
	if !ok || val == nil {
		return keys
	}
	switch m := val.(type) {
	case map[string]any:
		for k := range m {
			keys[k] = true
		}
	case map[any]any:
		for k := range m {
			if s, ok := k.(string); ok {
				keys[s] = true
			}
		}
	}
	return keys
}

func containsBibCitation(bracketed string) bool {
	matches := narrativeKeyRe.FindAllStringSubmatchIndex(bracketed, -1)
	for _, loc := range matches {
		mStart := loc[0]
		key := bracketed[loc[2]:loc[3]]
		if citations.IsCrossRef(key) {
			continue
		}
		// Inside brackets, allow [-@key], [@key], [see @key], [@a; @b].
		if mStart > 0 && isEmailOrEscapePrev(bracketed[mStart-1]) {
			continue
		}
		return true
	}
	return false
}

func isEmailOrEscapePrev(b byte) bool {
	isAlnum := (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
	return isAlnum || b == '\\' || b == '_' || b == '.'
}

func isInvalidNarrativePrev(b byte) bool {
	return isEmailOrEscapePrev(b) || b == '-' || b == '+' || b == '['
}

func isInsideHTMLTag(s string, pos int) bool {
	for i := pos - 1; i >= 0; i-- {
		switch s[i] {
		case '>':
			return false
		case '<':
			return true
		case '\n':
			return false
		}
	}
	return false
}

func overlaps(ranges [][2]int, start, end int) bool {
	for _, r := range ranges {
		if start < r[1] && end > r[0] {
			return true
		}
	}
	return false
}

func findAcronymTokens(segment string, acronymKeys map[string]bool, taken [][2]int) []Token {
	out := []Token{}
	n := len(segment)
	for i := 0; i < n; i++ {
		if segment[i] != '+' {
			continue
		}
		if i > 0 && isWordChar(segment[i-1]) {
			continue
		}
		if isInsideHTMLTag(segment, i) {
			continue
		}

		prefixEnd := i + 1
		if prefixEnd < n && segment[prefixEnd] == '+' {
			prefixEnd++
		}
		// Must immediately be followed by an identifier start (no space, e.g. not "+ item").
		if prefixEnd >= n || !isIdentStart(segment[prefixEnd]) {
			continue
		}

		wordEnd := prefixEnd
		for wordEnd < n && isIdentChar(segment[wordEnd]) {
			wordEnd++
		}
		word := segment[prefixEnd:wordEnd]
		if !matchesAcronymKey(word, acronymKeys) {
			continue
		}
		if overlaps(taken, i, wordEnd) {
			continue
		}
		out = append(out, Token{
			Kind:  TokenAcronym,
			Start: i,
			End:   wordEnd,
			Raw:   segment[i:wordEnd],
		})
		taken = append(taken, [2]int{i, wordEnd})
		i = wordEnd - 1
	}
	return out
}

func matchesAcronymKey(word string, keys map[string]bool) bool {
	if keys[word] {
		return true
	}
	// pandoc-acro optional suffixes: s (plural), f (full), l (long), fs, ls.
	for _, suffix := range []string{"fs", "ls", "s", "f", "l"} {
		if base, ok := strings.CutSuffix(word, suffix); ok && keys[base] {
			return true
		}
	}
	return false
}

func isWordChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '+'
}

func isIdentStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '-'
}

// ProtectedRanges returns sorted, non-overlapping [start, end) byte ranges in
// body that must be skipped during citation/acronym scanning:
//   - fenced code blocks (``` or ~~~)
//   - inline code spans (`...`)
//   - HTML comments (<!-- ... -->)
//   - <style>...</style> and <script>...</script> blocks
//   - display ($$...$$) and inline ($...$) math
func ProtectedRanges(body string) [][2]int {
	return scanProtected(body, true)
}

// codeRanges returns only fenced code blocks and inline code spans, used by
// metadata interpolation so {{title}} inside HTML comments or raw HTML still works.
func codeRanges(body string) [][2]int {
	return scanProtected(body, false)
}

func scanProtected(body string, includeHTMLAndMath bool) [][2]int {
	ranges := [][2]int{}
	n := len(body)
	i := 0
	atLineStart := true

	for i < n {
		// 1. Fenced code blocks at line start (up to 3 leading spaces).
		if atLineStart {
			if end, ok := matchFencedCode(body, i); ok {
				ranges = append(ranges, [2]int{i, end})
				i = end
				atLineStart = true
				continue
			}
		}

		ch := body[i]

		// 2. Inline code spans.
		if ch == '`' {
			if end, ok := matchInlineCode(body, i); ok {
				ranges = append(ranges, [2]int{i, end})
				i = end
				atLineStart = false
				continue
			}
		}

		if includeHTMLAndMath {
			// 3. HTML comments: <!-- ... -->
			if ch == '<' && strings.HasPrefix(body[i:], "<!--") {
				end := n
				if closeIdx := strings.Index(body[i+4:], "-->"); closeIdx != -1 {
					end = i + 4 + closeIdx + 3
				}
				ranges = append(ranges, [2]int{i, end})
				i = end
				atLineStart = end > 0 && body[end-1] == '\n'
				continue
			}

			// 4. <style>...</style> and <script>...</script> blocks.
			if ch == '<' {
				if end, ok := matchRawElement(body, i, "style"); ok {
					ranges = append(ranges, [2]int{i, end})
					i = end
					atLineStart = end > 0 && body[end-1] == '\n'
					continue
				}
				if end, ok := matchRawElement(body, i, "script"); ok {
					ranges = append(ranges, [2]int{i, end})
					i = end
					atLineStart = end > 0 && body[end-1] == '\n'
					continue
				}
			}

			// 5. Display math ($$...$$) and inline math ($...$).
			if ch == '$' && (i == 0 || body[i-1] != '\\') {
				if end, ok := matchMath(body, i); ok {
					ranges = append(ranges, [2]int{i, end})
					i = end
					atLineStart = end > 0 && body[end-1] == '\n'
					continue
				}
			}
		}

		atLineStart = ch == '\n'
		i++
	}

	return ranges
}

func matchFencedCode(body string, start int) (int, bool) {
	n := len(body)
	p := start
	spaces := 0
	for p < n && body[p] == ' ' && spaces < 3 {
		p++
		spaces++
	}
	if p >= n || (body[p] != '`' && body[p] != '~') {
		return 0, false
	}
	fenceChar := body[p]
	fenceLen := 0
	for p < n && body[p] == fenceChar {
		p++
		fenceLen++
	}
	if fenceLen < 3 {
		return 0, false
	}
	// Advance to end of opening fence line.
	for p < n && body[p] != '\n' {
		p++
	}
	if p < n {
		p++
	}

	// Scan for closing fence.
	for p < n {
		lineStart := p
		lineEnd := strings.IndexByte(body[p:], '\n')
		var line string
		if lineEnd == -1 {
			line = body[p:]
			p = n
		} else {
			line = body[p : p+lineEnd]
			p = p + lineEnd + 1
		}
		trimmed := strings.TrimSpace(strings.TrimRight(line, "\r"))
		if len(trimmed) >= fenceLen && allByte(trimmed, fenceChar) {
			_ = lineStart
			return p, true
		}
	}
	return n, true
}

func allByte(s string, b byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != b {
			return false
		}
	}
	return len(s) > 0
}

func matchInlineCode(body string, start int) (int, bool) {
	n := len(body)
	ticks := 0
	for start+ticks < n && body[start+ticks] == '`' {
		ticks++
	}
	p := start + ticks
	for p < n {
		if body[p] == '`' {
			closeTicks := 0
			for p+closeTicks < n && body[p+closeTicks] == '`' {
				closeTicks++
			}
			if closeTicks == ticks {
				return p + closeTicks, true
			}
			p += closeTicks
			continue
		}
		p++
	}
	return 0, false
}

func matchRawElement(body string, start int, tag string) (int, bool) {
	openPrefix := "<" + tag
	if len(body)-start < len(openPrefix)+1 {
		return 0, false
	}
	if !strings.EqualFold(body[start:start+len(openPrefix)], openPrefix) {
		return 0, false
	}
	after := body[start+len(openPrefix)]
	if after != '>' && after != ' ' && after != '\t' && after != '\n' && after != '\r' {
		return 0, false
	}
	openEnd := strings.IndexByte(body[start:], '>')
	if openEnd == -1 {
		return 0, false
	}
	searchFrom := start + openEnd + 1
	closeTag := "</" + tag + ">"
	lower := strings.ToLower(body[searchFrom:])
	if idx := strings.Index(lower, closeTag); idx != -1 {
		return searchFrom + idx + len(closeTag), true
	}
	return len(body), true
}

func matchMath(body string, start int) (int, bool) {
	n := len(body)
	// Display math: $$...$$
	if start+1 < n && body[start+1] == '$' {
		p := start + 2
		for p+1 < n {
			if body[p] == '\\' {
				p += 2
				continue
			}
			if body[p] == '$' && body[p+1] == '$' {
				return p + 2, true
			}
			p++
		}
		return 0, false
	}

	// Inline math: $...$ (Pandoc rules: char after opening $ not space,
	// char before closing $ not space, single line).
	if start+1 >= n || body[start+1] == ' ' || body[start+1] == '\t' || body[start+1] == '\n' {
		return 0, false
	}
	p := start + 1
	for p < n {
		if body[p] == '\n' {
			return 0, false
		}
		if body[p] == '\\' {
			p += 2
			continue
		}
		if body[p] == '$' {
			if p > start+1 && body[p-1] != ' ' && body[p-1] != '\t' {
				return p + 1, true
			}
			return 0, false
		}
		p++
	}
	return 0, false
}
