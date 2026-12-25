package parser

import (
	"strings"
	"testing"

	"github.com/lonion-1/kuvelon-vein/internal/engine"
	"github.com/lonion-1/kuvelon-vein/internal/model"
)

func urls(tasks []model.Task) map[string]model.Task {
	m := make(map[string]model.Task, len(tasks))
	for _, t := range tasks {
		m[t.URL] = t
	}
	return m
}

func TestExtractHTML(t *testing.T) {
	body := []byte(`<!doctype html><html><head>
<link rel="stylesheet" href="/static/app.css">
<script src="/static/chunk-1.js"></script>
</head><body>
<a href="/about">About</a>
<a href="https://example.com/pricing?utm_source=x">Pricing</a>
<a href="mailto:a@example.com">mail</a>
<a href="#section">anchor</a>
<a href="#/dashboard/settings">spa</a>
<img src="/img/logo.png">
<iframe src="/embed/widget"></iframe>
<form action="/search" method="get"><input name="q"></form>
<script>fetch("/api/v1/me"); const u = ` + "`/users/${id}/posts`" + `;</script>
</body></html>`)
	tasks := New().Extract("https://example.com/index.html",
		engine.FetchResponse{ContentType: "text/html", Body: body})
	got := urls(tasks)

	checks := map[string]struct {
		source model.Source
		kind   model.URLKind
	}{
		"https://example.com/about":                          {model.SourceHTML, model.KindPage},
		"https://example.com/static/chunk-1.js":              {model.SourceHTML, model.KindJS},
		"https://example.com/static/app.css":                 {model.SourceHTML, model.KindStatic},
		"https://example.com/embed/widget":                   {model.SourceHTML, model.KindPage},
		"https://example.com/search":                         {model.SourceForm, model.KindPage},
		"https://example.com/api/v1/me":                      {model.SourceJS, model.KindAPI},
		"https://example.com/users/":                         {model.SourceJS, model.KindPage},
		"https://example.com/index.html#/dashboard/settings": {model.SourceHTML, model.KindPage},
	}
	for u, want := range checks {
		task, ok := got[u]
		if !ok {
			t.Errorf("missing %s (got %v)", u, keys(got))
			continue
		}
		if task.Source != want.source || task.Kind != want.kind {
			t.Errorf("%s: source=%s kind=%s, want %s/%s", u, task.Source, task.Kind, want.source, want.kind)
		}
		if task.Method != "GET" {
			t.Errorf("%s: method=%q", u, task.Method)
		}
	}
	for u := range got {
		if strings.HasPrefix(u, "mailto:") || strings.HasSuffix(u, "#section") {
			t.Errorf("should have been dropped: %s", u)
		}
	}
}

func keys(m map[string]model.Task) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestExtractJS(t *testing.T) {
	body := []byte("var a='/api/v2/items?page=1';" +
		"fetch(\"https://api.example.com/v1/users\");" +
		"const r=`/orders/${oid}`;" +
		"import('./lazy.js');" +
		"const s='not a route';" +
		"const t=\"/has space/x\";")
	tasks := New().Extract("https://example.com/static/main.js",
		engine.FetchResponse{ContentType: "application/javascript", Body: body})
	got := urls(tasks)
	for _, u := range []string{
		"https://example.com/api/v2/items?page=1",
		"https://api.example.com/v1/users",
		"https://example.com/orders/",
		"https://example.com/static/lazy.js",
	} {
		task, ok := got[u]
		if !ok {
			t.Errorf("missing %s (got %v)", u, keys(got))
			continue
		}
		if task.Source != model.SourceJS {
			t.Errorf("%s source=%s", u, task.Source)
		}
	}
	if len(tasks) != 4 {
		t.Fatalf("want 4 tasks, got %d: %v", len(tasks), keys(got))
	}
}

func TestParseRobotsAndSitemap(t *testing.T) {
	robots := []byte("User-agent: *\nDisallow: /admin\nSitemap: https://example.com/sitemap.xml\nSitemap: /sitemap-news.xml\n")
	tasks := ParseRobots(robots, "https://example.com/robots.txt")
	if len(tasks) != 2 {
		t.Fatalf("robots tasks=%d", len(tasks))
	}
	for _, task := range tasks {
		if task.Kind != model.KindManifest || task.Source != model.SourceManifest {
			t.Errorf("robots task %+v", task)
		}
	}

	sitemap := []byte(`<?xml version="1.0"?><urlset>
<url><loc>https://example.com/</loc></url>
<url><loc>https://example.com/blog/post-1?a=1&amp;b=2</loc></url>
<url><loc>ftp://example.com/x</loc></url>
</urlset>`)
	tasks = ParseSitemap(sitemap)
	if len(tasks) != 2 {
		t.Fatalf("sitemap tasks=%d: %+v", len(tasks), tasks)
	}
	if tasks[1].URL != "https://example.com/blog/post-1?a=1&b=2" {
		t.Errorf("loc unescape: %s", tasks[1].URL)
	}
}

func TestExtractDispatchManifest(t *testing.T) {
	tasks := New().Extract("https://example.com/robots.txt",
		engine.FetchResponse{ContentType: "text/plain", Body: []byte("Sitemap: https://example.com/sitemap.xml\n")})
	if len(tasks) != 1 || tasks[0].Kind != model.KindManifest {
		t.Fatalf("dispatch robots: %+v", tasks)
	}
}

func TestExtractParamKeys(t *testing.T) {
	keys := ExtractParamKeys("https://example.com/search?q=x&page=2#/r?tab=a",
		[]byte(`{"user":{"id":1,"name":"n"},"items":[{"sku":"s"}]}`))
	want := map[string]bool{"q": true, "page": true, "#tab": true, "user": true, "id": true, "name": true, "items": true, "sku": true}
	if len(keys) != len(want) {
		t.Fatalf("keys=%v", keys)
	}
	for _, k := range keys {
		if !want[k] {
			t.Errorf("unexpected key %q in %v", k, keys)
		}
	}

	form := ExtractParamKeys("https://example.com/x", []byte("a=1&b=2"))
	if len(form) != 2 || form[0] != "a" || form[1] != "b" {
		t.Fatalf("form keys=%v", form)
	}
}
