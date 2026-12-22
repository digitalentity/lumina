package slides

import (
	"fmt"
	"regexp"
	"strings"
)

var refsPlaceholderRe = regexp.MustCompile(`(?i)<div\s+id=["']refs["']\s*(?:/>|>\s*</div>)`)

// InjectReferences inserts CSL bibliography entries into the slide deck body.
// If refEntries is empty, any empty <div id="refs"></div> placeholder is removed.
// When refEntries is non-empty:
//   - If <div id="refs"></div> is present, page 1 replaces the placeholder and
//     any overflow pages are inserted immediately after as `## References (k/N)` slides.
//   - Otherwise, `## References` (or `## References (1/N)` ... `## References (N/N)`)
//     slide(s) are auto-appended to the end of the deck.
//
// refsPerSlide <= 0 disables pagination and places all entries on a single slide.
func InjectReferences(body string, refEntries []string, refsPerSlide int) string {
	if len(refEntries) == 0 {
		return refsPlaceholderRe.ReplaceAllString(body, "")
	}

	pages := paginateRefs(refEntries, refsPerSlide)
	renderPage := func(entries []string) string {
		return "<div class=\"references csl-bib-body\">\n" + strings.Join(entries, "\n") + "\n</div>"
	}

	if loc := refsPlaceholderRe.FindStringIndex(body); loc != nil {
		var replacement strings.Builder
		replacement.WriteString(renderPage(pages[0]))
		for i := 1; i < len(pages); i++ {
			replacement.WriteString(fmt.Sprintf("\n\n---\n\n## References (%d/%d)\n\n", i+1, len(pages)))
			replacement.WriteString(renderPage(pages[i]))
		}
		return body[:loc[0]] + replacement.String() + body[loc[1]:]
	}

	var out strings.Builder
	out.WriteString(strings.TrimRight(body, " \t\r\n"))
	if len(pages) == 1 {
		out.WriteString("\n\n---\n\n## References\n\n")
		out.WriteString(renderPage(pages[0]))
		out.WriteByte('\n')
		return out.String()
	}

	for i, page := range pages {
		out.WriteString(fmt.Sprintf("\n\n---\n\n## References (%d/%d)\n\n", i+1, len(pages)))
		out.WriteString(renderPage(page))
		out.WriteByte('\n')
	}
	return out.String()
}

func paginateRefs(entries []string, perSlide int) [][]string {
	if perSlide <= 0 || len(entries) <= perSlide {
		return [][]string{entries}
	}
	pages := make([][]string, 0, (len(entries)+perSlide-1)/perSlide)
	for start := 0; start < len(entries); start += perSlide {
		end := min(start+perSlide, len(entries))
		pages = append(pages, entries[start:end])
	}
	return pages
}
