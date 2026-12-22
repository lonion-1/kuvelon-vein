package fetcher

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"sync"
	"time"
)

// wafMarkers are lowercase substrings typical of bot-challenge / WAF block
// pages. They are matched against the (capped) response body only, never
// logged.
var wafMarkers = [][]byte{
	[]byte("just a moment"),
	[]byte("attention required"),
	[]byte("cf-chl"),
	[]byte("challenge-platform"),
	[]byte("verify you are human"),
	[]byte("are you a robot"),
	[]byte("bot detection"),
	[]byte("captcha"),
	[]byte("access denied"),
	[]byte("request blocked"),
	[]byte("security check"),
}

// IsWAFBlock reports whether a response looks like a WAF / rate-limit block
// rather than real content. A bare 429 always counts (rate limited); 403 and
// 503 only count when a challenge marker is present in the body, so a plain
// application-level 403 is not mistaken for a WAF wall.
func IsWAFBlock(status int, body []byte) bool {
	switch status {
	case 429:
		return true
	case 403, 503:
		lower := bytes.ToLower(body)
		for _, m := range wafMarkers {
			if bytes.Contains(lower, m) {
				return true
			}
		}
	}
	return false
}

// parseRetryAfter reads a Retry-After header value in delta-seconds form.
// HTTP-date form is ignored (returns 0). The result is capped by the caller.
func parseRetryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	secs, err := strconv.Atoi(v)
	if err != nil || secs <= 0 {
		return 0
	}
	return time.Duration(secs) * time.Second
}

const (
	backoffBase = 2 * time.Second
	backoffCap  = 60 * time.Second
)

// hostBackoff tracks per-host exponential backoff after WAF/429 responses.
type hostBackoff struct {
	mu    sync.Mutex
	until map[string]time.Time
	fails map[string]int
}

func newHostBackoff() *hostBackoff {
	return &hostBackoff{
		until: make(map[string]time.Time),
		fails: make(map[string]int),
	}
}

// wait blocks until the host's backoff window has passed or ctx is done.
func (b *hostBackoff) wait(ctx context.Context, host string) error {
	b.mu.Lock()
	until := b.until[host]
	b.mu.Unlock()
	d := time.Until(until)
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// penalize records a block for host and extends its backoff window.
// retryAfter (from the response header) wins when larger than the computed
// exponential delay; both are capped at backoffCap.
func (b *hostBackoff) penalize(host string, retryAfter time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.fails[host]++
	delay := backoffBase << min(b.fails[host]-1, 5)
	if retryAfter > delay {
		delay = retryAfter
	}
	if delay > backoffCap {
		delay = backoffCap
	}
	if until := time.Now().Add(delay); until.After(b.until[host]) {
		b.until[host] = until
	}
}

// reset clears backoff state after a clean response from host.
func (b *hostBackoff) reset(host string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.until, host)
	delete(b.fails, host)
}
