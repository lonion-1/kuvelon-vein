package frontier

import (
	"errors"
	"net/url"
	"strings"
)

var (
	ErrURLLength     = errors.New("trap: url exceeds max length")
	ErrMaxDepth      = errors.New("trap: path exceeds max depth")
	ErrTooManyParams = errors.New("trap: too many query params")
	ErrRepeatingPath = errors.New("trap: repeating path segments")
)

type TrapConfig struct {
	MaxURLLength    int
	MaxPathDepth    int
	MaxQueryParams  int
	MaxRepeatWord   int
}

type TrapGuard struct {
	cfg TrapConfig
}

func NewTrapGuard(cfg TrapConfig) *TrapGuard {
	if cfg.MaxURLLength <= 0 {
		cfg.MaxURLLength = 2048
	}
	if cfg.MaxPathDepth <= 0 {
		cfg.MaxPathDepth = 10
	}
	if cfg.MaxQueryParams <= 0 {
		cfg.MaxQueryParams = 20
	}
	if cfg.MaxRepeatWord <= 0 {
		cfg.MaxRepeatWord = 4
	}
	return &TrapGuard{cfg: cfg}
}

func (t *TrapGuard) Check(canonicalURL string) error {
	if len(canonicalURL) > t.cfg.MaxURLLength {
		return ErrURLLength
	}
	u, err := url.Parse(canonicalURL)
	if err != nil {
		return err
	}
	if u.RawQuery != "" {
		if q, qErr := url.ParseQuery(u.RawQuery); qErr == nil && len(q) > t.cfg.MaxQueryParams {
			return ErrTooManyParams
		}
	}

	raw := strings.Trim(u.Path, "/")
	if raw == "" {
		return nil
	}
	segs := strings.Split(raw, "/")
	if len(segs) > t.cfg.MaxPathDepth {
		return ErrMaxDepth
	}
	if hasRepeatingSequence(segs) || t.hasExcessWordRepeat(segs) {
		return ErrRepeatingPath
	}
	return nil
}

func hasRepeatingSequence(segs []string) bool {
	n := len(segs)
	for k := 1; k <= 4 && k*2 <= n; k++ {
		for i := 0; i+2*k <= n; i++ {
			match := true
			for j := 0; j < k; j++ {
				if segs[i+j] != segs[i+k+j] {
					match = false
					break
				}
			}
			if match {
				// k==1 butuh 3x berturut-turut (/a/a/a), k>=2 cukup 2x (/a/b/a/b).
				if k == 1 {
					if i+3 <= n && segs[i] == segs[i+2] {
						return true
					}
					continue
				}
				return true
			}
		}
	}
	return false
}

func (t *TrapGuard) hasExcessWordRepeat(segs []string) bool {
	counts := make(map[string]int, len(segs))
	for _, s := range segs {
		if isAllDigits(s) {
			continue // hindari false positive di path REST bertingkat dengan ID sama
		}
		counts[s]++
		if counts[s] >= t.cfg.MaxRepeatWord {
			return true
		}
	}
	return false
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
