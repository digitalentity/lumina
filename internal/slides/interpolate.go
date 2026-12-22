// Package slides implements Marp slide preprocessing, surgical Pandoc
// citation/acronym resolution, theme resolution, and Marp CLI invocation.
package slides

import (
	"fmt"
	"strings"
)

// SplitFrontmatter splits an optional leading YAML frontmatter block
// (`---\n...\n---\n`) from the Markdown body. When hasFrontmatter is true,
// frontmatter + body equals src byte-for-byte.
func SplitFrontmatter(src string) (frontmatter, body string, hasFrontmatter bool) {
	var start int
	switch {
	case strings.HasPrefix(src, "---\n"):
		start = 4
	case strings.HasPrefix(src, "---\r\n"):
		start = 5
	default:
		return "", src, false
	}

	rest := src[start:]
	pos := 0
	for pos < len(rest) {
		lineEnd := strings.IndexByte(rest[pos:], '\n')
		var line string
		var nextPos int
		if lineEnd == -1 {
			line = rest[pos:]
			nextPos = len(rest)
		} else {
			line = rest[pos : pos+lineEnd]
			nextPos = pos + lineEnd + 1
		}

		trimmed := strings.TrimRight(line, "\r")
		if trimmed == "---" || trimmed == "..." {
			splitAt := start + nextPos
			return src[:splitAt], src[splitAt:], true
		}
		pos = nextPos
	}

	return "", src, false
}

// InterpolateMetadata replaces {{title}}, {{subtitle}}, {{author}}, and {{date}}
// tokens in src using values from rawMeta. In the body, fenced code blocks and
// inline code spans are left untouched.
func InterpolateMetadata(src string, rawMeta map[string]any) string {
	if len(rawMeta) == 0 {
		return src
	}

	replacements := buildMetaReplacements(rawMeta)
	if len(replacements) == 0 {
		return src
	}

	fm, body, hasFM := SplitFrontmatter(src)
	if hasFM {
		fm = applyTokenReplacements(fm, replacements)
	}

	body = interpolateBody(body, replacements)
	return fm + body
}

func buildMetaReplacements(rawMeta map[string]any) map[string]string {
	out := map[string]string{}
	if s := formatScalar(rawMeta["title"]); s != "" {
		out["{{title}}"] = s
	}
	if s := formatScalar(rawMeta["subtitle"]); s != "" {
		out["{{subtitle}}"] = s
	}
	if s := formatAuthor(rawMeta["author"]); s != "" {
		out["{{author}}"] = s
	}
	if s := formatScalar(rawMeta["date"]); s != "" {
		out["{{date}}"] = s
	}
	return out
}

func formatScalar(val any) string {
	if val == nil {
		return ""
	}
	switch v := val.(type) {
	case string:
		return strings.TrimSpace(v)
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func formatAuthor(val any) string {
	if val == nil {
		return ""
	}
	switch v := val.(type) {
	case string:
		return strings.TrimSpace(v)
	case []string:
		names := make([]string, 0, len(v))
		for _, item := range v {
			if s := strings.TrimSpace(item); s != "" {
				names = append(names, s)
			}
		}
		return strings.Join(names, ", ")
	case []any:
		names := make([]string, 0, len(v))
		for _, item := range v {
			if name := extractAuthorName(item); name != "" {
				names = append(names, name)
			}
		}
		return strings.Join(names, ", ")
	case map[string]any:
		return extractAuthorName(v)
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func extractAuthorName(item any) string {
	switch a := item.(type) {
	case string:
		return strings.TrimSpace(a)
	case map[string]any:
		if name, ok := a["name"]; ok {
			return formatScalar(name)
		}
	case map[any]any:
		if name, ok := a["name"]; ok {
			return formatScalar(name)
		}
	}
	return ""
}

func applyTokenReplacements(s string, replacements map[string]string) string {
	out := s
	for tok, val := range replacements {
		out = strings.ReplaceAll(out, tok, val)
	}
	return out
}

func interpolateBody(body string, replacements map[string]string) string {
	protected := codeRanges(body)
	if len(protected) == 0 {
		return applyTokenReplacements(body, replacements)
	}

	var b strings.Builder
	b.Grow(len(body))
	cursor := 0
	for _, r := range protected {
		if r[0] > cursor {
			b.WriteString(applyTokenReplacements(body[cursor:r[0]], replacements))
		}
		b.WriteString(body[r[0]:r[1]])
		cursor = r[1]
	}
	if cursor < len(body) {
		b.WriteString(applyTokenReplacements(body[cursor:], replacements))
	}
	return b.String()
}
