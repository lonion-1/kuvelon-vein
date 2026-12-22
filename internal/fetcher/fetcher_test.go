package fetcher

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lonion-1/kuvelon-vein/internal/config"
	"github.com/lonion-1/kuvelon-vein/internal/guard/scope"
	"github.com/lonion-1/kuvelon-vein/internal/model"
)

func testClient(cfg config.Config) *Client {
	// Local httptest servers live on 127.0.0.1, which the SSRF dialer
	// blocks by design; tests go through NewWithTransport instead.
	return NewWithTransport(cfg, scope.Bundle{Hosts: []string{"127.0.0.1"}}, http.DefaultTransport)
}

func TestFetchGETAndUserAgent(t *testing.T) {
	var gotUA, gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA, gotMethod = r.UserAgent(), r.Method
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html>ok</html>"))
	}))
	defer srv.Close()

	cfg := config.Default()
	cfg.UserAgent = "test-agent/9"
	resp, err := testClient(cfg).Fetch(context.Background(), model.Task{URL: srv.URL + "/", Method: "GET"})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if resp.StatusCode != 200 || !strings.Contains(string(resp.Body), "ok") {
		t.Fatalf("unexpected resp: %+v body=%q", resp, resp.Body)
	}
	if gotMethod != http.MethodGet || gotUA != "test-agent/9" {
		t.Fatalf("method=%q ua=%q", gotMethod, gotUA)
	}
	if resp.FinalURL != srv.URL+"/" || resp.ContentLength != int64(len(resp.Body)) {
		t.Fatalf("final=%q len=%d", resp.FinalURL, resp.ContentLength)
	}
}

func TestFetchRejectsNonGET(t *testing.T) {
	_, err := testClient(config.Default()).Fetch(context.Background(),
		model.Task{URL: "https://example.com/", Method: "POST"})
	if err == nil {
		t.Fatal("POST must be rejected")
	}
}

func TestFetchBodyCap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("a", 10000)))
	}))
	defer srv.Close()

	cfg := config.Default()
	cfg.BodyCapBytes = 100
	resp, err := testClient(cfg).Fetch(context.Background(), model.Task{URL: srv.URL})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(resp.Body) != 100 {
		t.Fatalf("body len = %d, want cap 100", len(resp.Body))
	}
}

func TestFetchRateLimitSpacesRequests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	cfg := config.Default()
	cfg.RatePerHost = 20 // 50ms interval
	c := testClient(cfg)
	start := time.Now()
	for i := 0; i < 3; i++ {
		if _, err := c.Fetch(context.Background(), model.Task{URL: srv.URL}); err != nil {
			t.Fatalf("Fetch %d: %v", i, err)
		}
	}
	if elapsed := time.Since(start); elapsed < 90*time.Millisecond {
		t.Fatalf("3 requests at 20/s finished in %v, limiter not spacing", elapsed)
	}
}

func TestIsWAFBlock(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   bool
	}{
		{429, "slow down", true},
		{403, "<title>Just a moment...</title>", true},
		{503, "Attention Required! | Cloudflare", true},
		{403, "forbidden: missing role", false},
		{200, "captcha solved", false},
		{404, "not found", false},
	}
	for _, tc := range cases {
		if got := IsWAFBlock(tc.status, []byte(tc.body)); got != tc.want {
			t.Errorf("IsWAFBlock(%d,%q)=%v want %v", tc.status, tc.body, got, tc.want)
		}
	}
}

func TestBackoffPenalizeAndReset(t *testing.T) {
	b := newHostBackoff()
	b.penalize("example.com", 0)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := b.wait(ctx, "example.com"); err == nil {
		t.Fatal("wait during backoff should respect ctx timeout")
	}
	b.reset("example.com")
	if err := b.wait(context.Background(), "example.com"); err != nil {
		t.Fatalf("wait after reset: %v", err)
	}
	if got := parseRetryAfter("7"); got != 7*time.Second {
		t.Fatalf("parseRetryAfter=%v", got)
	}
	if got := parseRetryAfter("Wed, 21 Oct 2026 07:28:00 GMT"); got != 0 {
		t.Fatalf("date-form Retry-After should be ignored, got %v", got)
	}
}

func TestBuildTLSConfig(t *testing.T) {
	cfg := BuildTLSConfig()
	if cfg.MinVersion != 0x0303 { // TLS 1.2
		t.Fatalf("MinVersion=%#x, want TLS1.2", cfg.MinVersion)
	}
}
