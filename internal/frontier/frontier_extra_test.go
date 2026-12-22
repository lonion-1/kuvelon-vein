package frontier

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/lonion-1/kuvelon-vein/internal/model"
)

func TestPriorityQueueOrder(t *testing.T) {
	q := NewPriorityQueue()
	q.PushTask(model.Task{URL: "https://example.com/page", Priority: 0})
	q.PushTask(model.Task{URL: "https://example.com/api", Priority: 30})
	q.PushTask(model.Task{URL: "https://example.com/chunk.js", Priority: 20})
	q.PushTask(model.Task{URL: "https://example.com/page2", Priority: 0})

	want := []string{
		"https://example.com/api",
		"https://example.com/chunk.js",
		"https://example.com/page",  // FIFO within priority 0
		"https://example.com/page2",
	}
	for _, u := range want {
		task, ok := q.PopTask()
		if !ok || task.URL != u {
			t.Fatalf("pop=%q ok=%v want %q", task.URL, ok, u)
		}
	}
	if _, ok := q.PopTask(); ok {
		t.Fatal("empty queue must report ok=false")
	}
}

func TestHostLimiter(t *testing.T) {
	h := NewHostLimiter(2)
	ctx := context.Background()
	if err := h.Acquire(ctx, "example.com"); err != nil {
		t.Fatal(err)
	}
	if !h.TryAcquire("example.com") {
		t.Fatal("second slot should be free")
	}
	if h.TryAcquire("example.com") {
		t.Fatal("third slot must be blocked at perHost=2")
	}
	if !h.TryAcquire("other.example.com") {
		t.Fatal("other host must have its own slots")
	}
	if got := h.InFlight("example.com"); got != 2 {
		t.Fatalf("InFlight=%d", got)
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	if err := h.Acquire(timeoutCtx, "example.com"); err == nil {
		t.Fatal("Acquire on full host must respect ctx")
	}
	h.Release("example.com")
	if !h.TryAcquire("example.com") {
		t.Fatal("released slot should be reusable")
	}
}

func TestCheckpointRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cp", "checkpoint.json")
	urls := []string{"https://example.com/a", "https://example.com/b"}
	if err := SaveCheckpoint(path, urls); err != nil {
		t.Fatalf("SaveCheckpoint: %v", err)
	}
	got, err := LoadCheckpoint(path)
	if err != nil {
		t.Fatalf("LoadCheckpoint: %v", err)
	}
	if len(got) != len(urls) || got[0] != urls[0] || got[1] != urls[1] {
		t.Fatalf("got %v want %v", got, urls)
	}
	if _, err := LoadCheckpoint(filepath.Join(t.TempDir(), "nope.json")); err == nil {
		t.Fatal("missing checkpoint must error")
	}
}
