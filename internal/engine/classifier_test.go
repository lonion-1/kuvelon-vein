package engine

import (
	"testing"

	"github.com/lonion-1/kuvelon-vein/internal/model"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		url, ct string
		want    model.URLKind
	}{
		{"https://example.com/static/chunk-abc.js", "", model.KindJS},
		{"https://example.com/app.mjs", "text/plain", model.KindJS},
		{"https://example.com/bundle", "application/javascript", model.KindJS},
		{"https://example.com/api/v1/users", "text/html", model.KindAPI},
		{"https://example.com/data.json", "", model.KindAPI},
		{"https://example.com/graphql", "", model.KindAPI},
		{"https://example.com/thing", "application/json; charset=utf-8", model.KindAPI},
		{"https://example.com/robots.txt", "text/plain", model.KindManifest},
		{"https://example.com/sitemap.xml", "", model.KindManifest},
		{"https://example.com/sitemap-news.xml.gz", "", model.KindManifest},
		{"https://example.com/openapi.json", "", model.KindManifest},
		{"https://example.com/swagger-ui/", "", model.KindManifest},
		{"https://example.com/logo.png", "", model.KindStatic},
		{"https://example.com/app.css", "", model.KindStatic},
		{"https://example.com/font.woff2", "", model.KindStatic},
		{"https://example.com/about", "text/html", model.KindPage},
		{"https://example.com/", "", model.KindPage},
		{"", "", model.KindUnknown},
	}
	for _, tc := range cases {
		if got := Classify(tc.url, tc.ct); got != tc.want {
			t.Errorf("Classify(%q,%q)=%s want %s", tc.url, tc.ct, got, tc.want)
		}
	}
}
