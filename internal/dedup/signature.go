package dedup

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
)

type Decision string

const (
	DecisionAllow         Decision = "allow"
	DecisionDropExact     Decision = "drop_exact"
	DecisionDropSignature Decision = "drop_signature"
	DecisionDropInvalid   Decision = "drop_invalid"
)

type Config struct {
	MaxSamplesPerSig int
	TrackingParams   []string
	TrackingPrefixes []string
}

type Result struct {
	Decision     Decision
	Host         string
	CanonicalURL string
	Pattern      string
	Signature    string
	ParamKeys    []string
	SampleIndex  int
	Err          error
}

type Stats struct {
	ExactSeen        int
	UniqueSignatures int
	Allowed          int64
	DroppedExact     int64
	DroppedSignature int64
}

type Gate struct {
	mu         sync.Mutex
	canon      *Canonicalizer
	maxSamples int
	exact      map[[16]byte]struct{}
	sigCount   map[[16]byte]int
	allowed    int64
	dropExact  int64
	dropSig    int64
}

func NewGate(cfg Config) *Gate {
	maxSamples := cfg.MaxSamplesPerSig
	if maxSamples <= 0 {
		maxSamples = 3
	}
	return &Gate{
		canon:      NewCanonicalizer(cfg.TrackingParams, cfg.TrackingPrefixes),
		maxSamples: maxSamples,
		exact:      make(map[[16]byte]struct{}),
		sigCount:   make(map[[16]byte]int),
	}
}

// Canonicalize bersifat pure (tanpa efek samping ke state dedup).
func (g *Gate) Canonicalize(rawURL string) (string, error) {
	return g.canon.Normalize(rawURL)
}

// Evaluate menormalisasi lalu langsung mengevaluasi ke dedup state.
func (g *Gate) Evaluate(method, rawURL string) Result {
	canon, err := g.canon.Normalize(rawURL)
	if err != nil {
		return Result{Decision: DecisionDropInvalid, Err: err}
	}
	return g.EvaluateCanonical(method, canon)
}

// EvaluateCanonical dipakai setelah URL lolos scope, danger-path, dan trap check.
func (g *Gate) EvaluateCanonical(method, canonicalURL string) Result {
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		method = "GET"
	}

	host, pat, paramKeys, err := Patternize(canonicalURL)
	if err != nil {
		return Result{Decision: DecisionDropInvalid, Err: err}
	}

	exactKey := hash128(method + "\x00" + canonicalURL)
	sigInput := method + "\x00" + host + "\x00" + pat + "\x00" + strings.Join(paramKeys, "\x00")
	sigKey := hash128(sigInput)
	sigHex := hex.EncodeToString(sigKey[:])

	g.mu.Lock()
	defer g.mu.Unlock()

	if _, seen := g.exact[exactKey]; seen {
		g.dropExact++
		return Result{
			Decision:     DecisionDropExact,
			Host:         host,
			CanonicalURL: canonicalURL,
			Pattern:      pat,
			Signature:    sigHex,
			ParamKeys:    paramKeys,
		}
	}

	count := g.sigCount[sigKey]
	if count >= g.maxSamples {
		g.dropSig++
		// Sengaja tidak dimasukkan ke g.exact agar URL trap tidak membengkakkan RAM.
		return Result{
			Decision:     DecisionDropSignature,
			Host:         host,
			CanonicalURL: canonicalURL,
			Pattern:      pat,
			Signature:    sigHex,
			ParamKeys:    paramKeys,
		}
	}

	g.exact[exactKey] = struct{}{}
	g.sigCount[sigKey] = count + 1
	g.allowed++

	return Result{
		Decision:     DecisionAllow,
		Host:         host,
		CanonicalURL: canonicalURL,
		Pattern:      pat,
		Signature:    sigHex,
		ParamKeys:    paramKeys,
		SampleIndex:  count + 1,
	}
}

func (g *Gate) Stats() Stats {
	g.mu.Lock()
	defer g.mu.Unlock()
	return Stats{
		ExactSeen:        len(g.exact),
		UniqueSignatures: len(g.sigCount),
		Allowed:          g.allowed,
		DroppedExact:     g.dropExact,
		DroppedSignature: g.dropSig,
	}
}

func hash128(s string) [16]byte {
	sum := sha256.Sum256([]byte(s))
	var out [16]byte
	copy(out[:], sum[:16])
	return out
}
