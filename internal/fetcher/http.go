// Package fetcher implements engine.Fetcher over net/http with the SSRF
// dialer, redirect guard, body cap, per-host rate limiting, and WAF backoff.
package fetcher

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/lonion-1/kuvelon-vein/internal/config"
	"github.com/lonion-1/kuvelon-vein/internal/engine"
	"github.com/lonion-1/kuvelon-vein/internal/guard/netguard"
	"github.com/lonion-1/kuvelon-vein/internal/guard/scope"
	"github.com/lonion-1/kuvelon-vein/internal/model"
)

const defaultUserAgent = "kuvelon-vein/1.0"

// Client is a GET-only HTTP fetcher bound to one scope bundle.
type Client struct {
	cfg    config.Config
	bundle scope.Bundle
	http   *http.Client

	rateMu sync.Mutex
	last   map[string]time.Time // host -> earliest next request start
	waf    *hostBackoff
}

// New builds a Client whose transport dials only through the SSRF-safe
// dialer (scope-allowed hosts, ports 80/443) and whose redirects are
// checked by the scope redirect guard (max 5 hops).
func New(cfg config.Config, bundle scope.Bundle) *Client {
	timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	transport := &http.Transport{
		DialContext: netguard.SafeDialer(netguard.SafeDialerConfig{
			DialTimeout:  timeout,
			KeepAlive:    30 * time.Second,
			AllowHost:    bundle.Allows,
			AllowedPorts: map[int]bool{80: true, 443: true},
		}),
		TLSClientConfig:       BuildTLSConfig(),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	return newClient(cfg, bundle, transport)
}

// NewWithTransport is like New but uses a caller-supplied RoundTripper
// instead of the guarded transport. It exists for tests against local
// httptest servers (127.0.0.1), which the SSRF dialer rightly blocks.
// Redirect guard, rate limiting, body cap, and WAF backoff still apply.
func NewWithTransport(cfg config.Config, bundle scope.Bundle, rt http.RoundTripper) *Client {
	return newClient(cfg, bundle, rt)
}

func newClient(cfg config.Config, bundle scope.Bundle, rt http.RoundTripper) *Client {
	timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &Client{
		cfg:    cfg,
		bundle: bundle,
		http: &http.Client{
			Transport: rt,
			Timeout:   timeout,
			CheckRedirect: scope.RedirectGuard(bundle, scope.RedirectPolicy{
				MaxHop: 5,
			}),
		},
		last: make(map[string]time.Time),
		waf:  newHostBackoff(),
	}
}

// Fetch performs a single GET for task. Non-GET tasks are rejected: the
// crawler never submits forms or mutates state.
func (c *Client) Fetch(ctx context.Context, task model.Task) (engine.FetchResponse, error) {
	if task.Method != "" && !strings.EqualFold(task.Method, http.MethodGet) {
		return engine.FetchResponse{}, fmt.Errorf("fetcher: method %q not allowed, GET only", task.Method)
	}
	u, err := url.Parse(task.URL)
	if err != nil {
		return engine.FetchResponse{}, fmt.Errorf("fetcher: parse url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return engine.FetchResponse{}, errors.New("fetcher: unsupported scheme")
	}
	host := u.Hostname()

	if err := c.waf.wait(ctx, host); err != nil {
		return engine.FetchResponse{}, err
	}
	if err := c.throttle(ctx, host); err != nil {
		return engine.FetchResponse{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, task.URL, nil)
	if err != nil {
		return engine.FetchResponse{}, err
	}
	ua := c.cfg.UserAgent
	if ua == "" {
		ua = defaultUserAgent
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json,text/javascript,*/*;q=0.8")

	resp, err := c.http.Do(req)
	if err != nil {
		return engine.FetchResponse{}, err
	}
	defer resp.Body.Close()

	capBytes := c.cfg.BodyCapBytes
	if capBytes <= 0 {
		capBytes = 2 << 20 // 2 MiB default
	}
	// Read one byte past the cap so truncation is detectable, then trim.
	body, err := io.ReadAll(io.LimitReader(resp.Body, capBytes+1))
	if err != nil {
		return engine.FetchResponse{}, err
	}
	if int64(len(body)) > capBytes {
		body = body[:capBytes]
	}

	if IsWAFBlock(resp.StatusCode, body) {
		c.waf.penalize(host, parseRetryAfter(resp.Header.Get("Retry-After")))
	} else if resp.StatusCode < 400 {
		c.waf.reset(host)
	}

	finalURL := task.URL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return engine.FetchResponse{
		FinalURL:      finalURL,
		StatusCode:    resp.StatusCode,
		ContentType:   resp.Header.Get("Content-Type"),
		ContentLength: int64(len(body)),
		Body:          body,
	}, nil
}

// throttle enforces the per-host minimum interval derived from
// cfg.RatePerHost (requests/second). Slots are reserved under the mutex so
// concurrent workers queue up spaced out instead of bursting.
func (c *Client) throttle(ctx context.Context, host string) error {
	if c.cfg.RatePerHost <= 0 {
		return nil
	}
	interval := time.Duration(float64(time.Second) / c.cfg.RatePerHost)
	if interval <= 0 {
		return nil
	}
	c.rateMu.Lock()
	now := time.Now()
	start := c.last[host]
	if start.Before(now) {
		start = now
	}
	c.last[host] = start.Add(interval)
	c.rateMu.Unlock()

	if d := time.Until(start); d > 0 {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
	return nil
}
