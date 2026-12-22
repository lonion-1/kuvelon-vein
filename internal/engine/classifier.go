package engine

import (
	"net/url"
	"path"
	"strings"

	"github.com/lonion-1/kuvelon-vein/internal/model"
)

var staticExts = map[string]bool{
	".css": true, ".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
	".svg": true, ".webp": true, ".avif": true, ".ico": true,
	".woff": true, ".woff2": true, ".ttf": true, ".otf": true, ".eot": true,
	".mp4": true, ".webm": true, ".mp3": true, ".ogg": true, ".wav": true,
	".pdf": true, ".zip": true, ".gz": true, ".tar": true, ".wasm": true,
	".txt": true, ".md": true, ".csv": true,
}

// Classify labels a URL by path shape first, then by content type.
// Manifest (robots/sitemap/OpenAPI) wins over static/API so that e.g.
// /openapi.json is not swallowed by the JSON->API rule, and JS wins over
// static so chunks stay crawlable.
func Classify(rawURL, contentType string) model.URLKind {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return model.KindUnknown
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return model.KindUnknown
	}
	p := strings.ToLower(u.Path)
	base := path.Base(p)
	ext := path.Ext(base)
	ct := strings.ToLower(contentType)

	switch {
	case base == "robots.txt",
		strings.HasPrefix(base, "sitemap") && (ext == ".xml" || ext == ".gz" || ext == ""),
		strings.Contains(p, "openapi"),
		strings.Contains(p, "swagger"),
		base == "manifest.json",
		strings.HasSuffix(p, "/.well-known/security.txt"):
		return model.KindManifest
	case ext == ".js" || ext == ".mjs" || ext == ".cjs",
		strings.Contains(ct, "javascript"), strings.Contains(ct, "ecmascript"):
		return model.KindJS
	case strings.Contains(p, "/api/"), strings.HasSuffix(p, "/api"),
		strings.Contains(p, "/graphql"),
		ext == ".json",
		strings.Contains(ct, "application/json"), strings.Contains(ct, "+json"):
		return model.KindAPI
	case staticExts[ext],
		strings.HasPrefix(ct, "image/"), strings.HasPrefix(ct, "font/"),
		strings.HasPrefix(ct, "video/"), strings.HasPrefix(ct, "audio/"),
		ct == "text/css":
		return model.KindStatic
	default:
		return model.KindPage
	}
}
