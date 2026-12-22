package dedup

import (
	"errors"
	"net"
	"net/url"
	"path"
	"sort"
	"strings"
)

var (
	ErrInvalidURL    = errors.New("invalid url")
	ErrUnsupported   = errors.New("unsupported scheme")
	ErrMissingHost   = errors.New("missing host")
)

type Canonicalizer struct {
	stripExact    map[string]struct{}
	stripPrefixes []string
}

func NewCanonicalizer(trackingParams, trackingPrefixes []string) *Canonicalizer {
	exact := make(map[string]struct{}, len(trackingParams))
	for _, p := range trackingParams {
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" {
			exact[p] = struct{}{}
		}
	}
	prefixes := make([]string, 0, len(trackingPrefixes))
	for _, p := range trackingPrefixes {
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" {
			prefixes = append(prefixes, p)
		}
	}
	return &Canonicalizer{
		stripExact:    exact,
		stripPrefixes: prefixes,
	}
}

func (c *Canonicalizer) Normalize(rawURL string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return "", ErrInvalidURL
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", ErrUnsupported
	}
	u.Scheme = scheme
	u.User = nil // cegah kebocoran kredensial di URL

	hostname := strings.ToLower(u.Hostname())
	if hostname == "" {
		return "", ErrMissingHost
	}
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	if port != "" {
		u.Host = net.JoinHostPort(hostname, port)
	} else if strings.Contains(hostname, ":") {
		u.Host = "[" + hostname + "]"
	} else {
		u.Host = hostname
	}

	u.Path = cleanURLPath(u.Path)
	u.RawPath = ""

	if u.RawQuery != "" {
		u.RawQuery = c.cleanQuery(u.RawQuery)
	}

	// Jaga fragment khusus rute SPA (#/ atau #!/), buang anchor HTML biasa (#section).
	u.Fragment = c.cleanFragment(u.Fragment)
	u.RawFragment = ""

	return u.String(), nil
}

func cleanURLPath(p string) string {
	if p == "" {
		return "/"
	}
	hadTrailing := strings.HasSuffix(p, "/")
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	cleaned := path.Clean(p)
	if hadTrailing && cleaned != "/" {
		cleaned += "/"
	}
	return cleaned
}

func (c *Canonicalizer) cleanQuery(rawQuery string) string {
	vals, err := url.ParseQuery(rawQuery)
	if err != nil || len(vals) == 0 {
		return ""
	}
	for k := range vals {
		if c.isTrackingParam(k) {
			delete(vals, k)
			continue
		}
		sort.Strings(vals[k])
	}
	return vals.Encode()
}

func (c *Canonicalizer) isTrackingParam(key string) bool {
	lk := strings.ToLower(key)
	if _, ok := c.stripExact[lk]; ok {
		return true
	}
	for _, pref := range c.stripPrefixes {
		if strings.HasPrefix(lk, pref) {
			return true
		}
	}
	return false
}

func (c *Canonicalizer) cleanFragment(frag string) string {
	if frag == "" {
		return ""
	}
	prefix := ""
	switch {
	case strings.HasPrefix(frag, "!/"):
		prefix = "!"
		frag = strings.TrimPrefix(frag, "!")
	case strings.HasPrefix(frag, "/"):
		// pertahankan apa adanya
	default:
		return ""
	}

	parts := strings.SplitN(frag, "?", 2)
	fPath := cleanURLPath(parts[0])
	if len(parts) == 2 {
		if fQuery := c.cleanQuery(parts[1]); fQuery != "" {
			return prefix + fPath + "?" + fQuery
		}
	}
	return prefix + fPath
}
