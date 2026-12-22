package frontier

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func defaultGuard() *TrapGuard {
	return NewTrapGuard(TrapConfig{
		MaxURLLength:   2048,
		MaxPathDepth:   10,
		MaxQueryParams: 20,
		MaxRepeatWord:  4,
	})
}

func TestRepeatingPairTrap(t *testing.T) {
	g := defaultGuard()
	for _, raw := range []string{
		"https://example.com/a/b/a/b",
		"https://example.com/catalog/page/catalog/page",
		"https://example.com/x/a/b/a/b/y",
	} {
		if err := g.Check(raw); !errors.Is(err, ErrRepeatingPath) {
			t.Errorf("Check(%q) error = %v, want ErrRepeatingPath", raw, err)
		}
	}
}

func TestTripleRepeatTrap(t *testing.T) {
	g := defaultGuard()
	for _, raw := range []string{
		"https://example.com/a/a/a",
		"https://example.com/calendar/2026/2026/2026",
	} {
		if err := g.Check(raw); !errors.Is(err, ErrRepeatingPath) {
			t.Errorf("Check(%q) error = %v, want ErrRepeatingPath", raw, err)
		}
	}
	// Only twice in a row is not a trap.
	if err := g.Check("https://example.com/a/a"); err != nil {
		t.Errorf("Check(/a/a) error = %v, want nil", err)
	}
}

func TestRepeatedRESTIDsAreNotTrap(t *testing.T) {
	g := defaultGuard()
	for _, raw := range []string{
		"https://example.com/tenants/42/users/42/roles/42",
		"https://example.com/users/123/posts/123/comments/123",
		"https://example.com/api/v1/orgs/7/teams/7/members/7",
	} {
		if err := g.Check(raw); err != nil {
			t.Errorf("Check(%q) error = %v, want nil (repeated numeric IDs are normal REST nesting)", raw, err)
		}
	}
}

func TestNormalPathsPass(t *testing.T) {
	g := defaultGuard()
	for _, raw := range []string{
		"https://example.com/",
		"https://example.com/users/123",
		"https://example.com/artikel/cara-membuat-kopi-susu",
		"https://example.com/search?q=kopi&page=2",
	} {
		if err := g.Check(raw); err != nil {
			t.Errorf("Check(%q) error = %v, want nil", raw, err)
		}
	}
}

func TestExcessWordRepeatTrap(t *testing.T) {
	g := defaultGuard()
	// "page" appears MaxRepeatWord (4) times without an adjacent repeat pair.
	raw := "https://example.com/page/one/page/two/page/three/page/four"
	if err := g.Check(raw); !errors.Is(err, ErrRepeatingPath) {
		t.Errorf("Check(%q) error = %v, want ErrRepeatingPath", raw, err)
	}
}

func TestURLTooLong(t *testing.T) {
	g := NewTrapGuard(TrapConfig{MaxURLLength: 64})
	raw := "https://example.com/" + strings.Repeat("a", 100)
	if err := g.Check(raw); !errors.Is(err, ErrURLLength) {
		t.Errorf("Check(long url) error = %v, want ErrURLLength", err)
	}
	if err := g.Check("https://example.com/short"); err != nil {
		t.Errorf("Check(short url) error = %v, want nil", err)
	}
}

func TestTooManyQueryParams(t *testing.T) {
	g := NewTrapGuard(TrapConfig{MaxQueryParams: 3})
	if err := g.Check("https://example.com/search?a=1&b=2&c=3&d=4"); !errors.Is(err, ErrTooManyParams) {
		t.Errorf("Check(4 params, max 3) error = %v, want ErrTooManyParams", err)
	}
	if err := g.Check("https://example.com/search?a=1&b=2&c=3"); err != nil {
		t.Errorf("Check(3 params, max 3) error = %v, want nil", err)
	}

	// Default limit (20) rejects a 21-param URL.
	var sb strings.Builder
	sb.WriteString("https://example.com/search?")
	for i := 0; i < 21; i++ {
		if i > 0 {
			sb.WriteString("&")
		}
		fmt.Fprintf(&sb, "p%d=%d", i, i)
	}
	if err := defaultGuard().Check(sb.String()); !errors.Is(err, ErrTooManyParams) {
		t.Errorf("Check(21 params, default max) error = %v, want ErrTooManyParams", err)
	}
}

func TestPathTooDeep(t *testing.T) {
	g := NewTrapGuard(TrapConfig{MaxPathDepth: 3})
	if err := g.Check("https://example.com/a/b/c/d"); !errors.Is(err, ErrMaxDepth) {
		t.Errorf("Check(depth 4, max 3) error = %v, want ErrMaxDepth", err)
	}
	if err := g.Check("https://example.com/a/b/c"); err != nil {
		t.Errorf("Check(depth 3, max 3) error = %v, want nil", err)
	}
}
