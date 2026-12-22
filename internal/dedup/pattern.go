package dedup

import (
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
)

var (
	reUUID = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	reDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	reInt  = regexp.MustCompile(`^[0-9]+$`)
)

var preservedExts = map[string]struct{}{
	".js": {}, ".mjs": {}, ".cjs": {}, ".map": {},
	".json": {}, ".xml": {}, ".txt": {}, ".css": {},
	".html": {}, ".htm": {}, ".php": {}, ".asp": {},
	".aspx": {}, ".jsp": {}, ".yaml": {}, ".yml": {},
	".graphql": {}, ".svg": {}, ".wasm": {},
}

// Patternize menerima canonical URL dan mengembalikan host, pattern, dan daftar key param terurut.
func Patternize(canonicalURL string) (host, pattern string, paramKeys []string, err error) {
	u, err := url.Parse(canonicalURL)
	if err != nil {
		return "", "", nil, err
	}

	patPath := tokenizePath(u.Path)
	keySet := make(map[string]struct{})

	if u.RawQuery != "" {
		if q, qErr := url.ParseQuery(u.RawQuery); qErr == nil {
			for k := range q {
				keySet[k] = struct{}{}
			}
		}
	}

	// Tokenisasi rute SPA di fragment jika ada, dan pisahkan key paramnya dengan awalan '#'.
	if frag := u.Fragment; strings.HasPrefix(frag, "/") || strings.HasPrefix(frag, "!/") {
		prefix := ""
		if strings.HasPrefix(frag, "!/") {
			prefix = "!"
			frag = strings.TrimPrefix(frag, "!")
		}
		parts := strings.SplitN(frag, "?", 2)
		patPath += "#" + prefix + tokenizePath(parts[0])
		if len(parts) == 2 {
			if fq, fqErr := url.ParseQuery(parts[1]); fqErr == nil {
				for k := range fq {
					keySet["#"+k] = struct{}{}
				}
			}
		}
	}

	if len(keySet) > 0 {
		paramKeys = make([]string, 0, len(keySet))
		for k := range keySet {
			paramKeys = append(paramKeys, k)
		}
		sort.Strings(paramKeys)
	}

	return u.Host, patPath, paramKeys, nil
}

func tokenizePath(p string) string {
	segs := strings.Split(p, "/")
	for i, seg := range segs {
		segs[i] = tokenizeSegment(seg)
	}
	return strings.Join(segs, "/")
}

func tokenizeSegment(seg string) string {
	if seg == "" {
		return ""
	}
	if _, keep := preservedExts[strings.ToLower(path.Ext(seg))]; keep {
		return seg
	}
	switch {
	case reUUID.MatchString(seg):
		return "{uuid}"
	case reDate.MatchString(seg):
		return "{date}"
	case reInt.MatchString(seg):
		return "{int}"
	case isHexHash(seg):
		return "{hash}"
	case isOpaqueToken(seg):
		return "{token}"
	default:
		return seg
	}
}

func isHexHash(s string) bool {
	if len(s) < 16 {
		return false
	}
	hasDigit := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			hasDigit = true
		case (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F'):
		default:
			return false
		}
	}
	return hasDigit
}

func isOpaqueToken(s string) bool {
	// Konservatif agar slug artikel bertanda hubung tidak ikut dilebur.
	if len(s) < 24 || strings.Count(s, "-") > 1 {
		return false
	}
	letters, digits := 0, 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			digits++
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
			letters++
		case c == '_' || c == '-':
		default:
			return false
		}
	}
	return letters >= 1 && digits >= 3
}
