package slides

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	htmlImgSrcRe = regexp.MustCompile(`(?i)(<img\b[^>]*?\bsrc=)(["'])([^"']+)(["'])`)
	cssURLRe     = regexp.MustCompile(`(?i)(url\()(&quot;|["']?)([^)&"']+)(&quot;|["']?)(\))`)
)

// EmbedHTMLAssets rewrites relative local image references (`<img src="...">`
// and CSS `url(...)`, such as Marp background images) in htmlPath into base64
// data URIs resolved against baseDir so the HTML slide deck is self-contained.
func EmbedHTMLAssets(htmlPath, baseDir string) error {
	raw, err := os.ReadFile(htmlPath)
	if err != nil {
		return fmt.Errorf("reading html slides for asset embedding: %w", err)
	}

	embedded, err := embedLocalImages(string(raw), baseDir)
	if err != nil {
		return err
	}
	if embedded == string(raw) {
		return nil
	}

	if err := os.WriteFile(htmlPath, []byte(embedded), 0644); err != nil {
		return fmt.Errorf("writing self-contained html slides: %w", err)
	}
	return nil
}

func embedLocalImages(htmlContent, baseDir string) (string, error) {
	cleanBase := filepath.Clean(baseDir)
	cache := map[string]string{}

	toDataURI := func(ref string) (string, bool) {
		if isExternalOrDataRef(ref) {
			return "", false
		}
		if uri, ok := cache[ref]; ok {
			return uri, true
		}

		// Strip optional query/fragment before resolving on disk.
		cleanRef := ref
		if idx := strings.IndexAny(cleanRef, "?#"); idx != -1 {
			cleanRef = cleanRef[:idx]
		}
		if cleanRef == "" {
			return "", false
		}

		resolved := filepath.Clean(filepath.Join(cleanBase, filepath.FromSlash(cleanRef)))
		// Only embed files inside baseDir (prevent escaping staging dir).
		if resolved != cleanBase && !strings.HasPrefix(resolved, cleanBase+string(filepath.Separator)) {
			return "", false
		}
		fi, err := os.Stat(resolved)
		if err != nil || fi.IsDir() {
			return "", false
		}

		data, err := os.ReadFile(resolved)
		if err != nil {
			return "", false
		}
		mime := detectImageMIME(resolved, data)
		uri := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
		cache[ref] = uri
		return uri, true
	}

	out := htmlImgSrcRe.ReplaceAllStringFunc(htmlContent, func(match string) string {
		sub := htmlImgSrcRe.FindStringSubmatch(match)
		if len(sub) != 5 || sub[2] != sub[4] {
			return match
		}
		uri, ok := toDataURI(sub[3])
		if !ok {
			return match
		}
		return sub[1] + sub[2] + uri + sub[4]
	})

	out = cssURLRe.ReplaceAllStringFunc(out, func(match string) string {
		sub := cssURLRe.FindStringSubmatch(match)
		if len(sub) != 6 || sub[2] != sub[4] {
			return match
		}
		uri, ok := toDataURI(sub[3])
		if !ok {
			return match
		}
		return sub[1] + sub[2] + uri + sub[4] + sub[5]
	})

	return out, nil
}

func isExternalOrDataRef(ref string) bool {
	lower := strings.ToLower(strings.TrimSpace(ref))
	return lower == "" ||
		strings.HasPrefix(lower, "data:") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "//") ||
		strings.HasPrefix(lower, "#") ||
		filepath.IsAbs(ref)
}

func detectImageMIME(path string, data []byte) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".avif":
		return "image/avif"
	default:
		return http.DetectContentType(data)
	}
}
