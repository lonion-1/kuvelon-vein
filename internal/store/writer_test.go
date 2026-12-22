package store

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lonion-1/kuvelon-vein/internal/model"
)

func TestWriterJSONL(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriter(&buf)
	ev := model.Event{
		SchemaVersion: model.SchemaVersionV1,
		RunID:         "run-test",
		Host:          "example.com",
		Method:        "GET",
		URL:           "https://example.com/a",
		CanonicalURL:  "https://example.com/a",
		Pattern:       "/a",
		Signature:     "sig",
		Source:        model.SourceSeed,
		Kind:          model.KindPage,
		StatusCode:    200,
		ContentLength: 42,
		DiscoveredAt:  time.Unix(0, 0).UTC(),
	}
	if err := w.Write(context.Background(), ev); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := w.Write(context.Background(), ev); err != nil {
		t.Fatalf("Write 2: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 JSONL lines, got %d: %q", len(lines), buf.String())
	}
	var decoded model.Event
	if err := json.Unmarshal([]byte(lines[0]), &decoded); err != nil {
		t.Fatalf("line not valid JSON: %v", err)
	}
	if decoded.SchemaVersion != model.SchemaVersionV1 || decoded.URL != ev.URL {
		t.Fatalf("decoded=%+v", decoded)
	}
}

func TestWriterCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := NewWriter(&bytes.Buffer{}).Write(ctx, model.Event{}); err == nil {
		t.Fatal("cancelled ctx must error")
	}
}

func TestKVRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "kv.json")
	kv, err := OpenKV(path)
	if err != nil {
		t.Fatalf("OpenKV: %v", err)
	}
	if _, ok := kv.Get("missing"); ok {
		t.Fatal("missing key reported present")
	}
	if err := kv.Put("slot", "default"); err != nil {
		t.Fatalf("Put: %v", err)
	}
	reopened, err := OpenKV(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if v, ok := reopened.Get("slot"); !ok || v != "default" {
		t.Fatalf("Get slot=%q ok=%v", v, ok)
	}
	if err := reopened.Delete("slot"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, ok := reopened.Get("slot"); ok {
		t.Fatal("deleted key still present")
	}

	mem, err := OpenKV("")
	if err != nil {
		t.Fatalf("OpenKV memory: %v", err)
	}
	if err := mem.Put("k", "v"); err != nil {
		t.Fatalf("memory Put: %v", err)
	}
	if v, _ := mem.Get("k"); v != "v" {
		t.Fatalf("memory Get=%q", v)
	}
}
