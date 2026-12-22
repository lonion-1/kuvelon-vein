package model

import "time"

const SchemaVersionV1 = "vein-event.v1"

type Source string

const (
	SourceSeed     Source = "seed"
	SourceHTML     Source = "html"
	SourceForm     Source = "form"
	SourceJS       Source = "js"
	SourceManifest Source = "manifest"
	SourceRedirect Source = "redirect"
)

type URLKind string

const (
	KindUnknown  URLKind = "unknown"
	KindPage     URLKind = "page"
	KindAPI      URLKind = "api"
	KindJS       URLKind = "js"
	KindManifest URLKind = "manifest"
	KindStatic   URLKind = "static"
)

// Task adalah unit kerja internal yang melewati pipeline.
type Task struct {
	URL       string
	Method    string
	Depth     int
	OriginURL string
	Source    Source
	Kind      URLKind
	Priority  int
}

// Event adalah kontrak JSONL bersih (vein-event.v1) yang kembali ke Vault.
type Event struct {
	SchemaVersion string    `json:"schema_version"`
	RunID         string    `json:"run_id"`
	Host          string    `json:"host"`
	Method        string    `json:"method"`
	URL           string    `json:"url"`
	CanonicalURL  string    `json:"canonical_url"`
	Pattern       string    `json:"pattern"`
	Signature     string    `json:"signature"`
	ParamKeys     []string  `json:"param_keys,omitempty"`
	Source        Source    `json:"source"`
	Kind          URLKind   `json:"kind"`
	OriginURL     string    `json:"origin_url,omitempty"`
	StatusCode    int       `json:"status_code"`
	ContentType   string    `json:"content_type,omitempty"`
	ContentLength int64     `json:"content_length"`
	Depth         int       `json:"depth"`
	DiscoveredAt  time.Time `json:"discovered_at"`
}
