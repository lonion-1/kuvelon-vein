// Package store persists crawl events as scrubbed JSONL and provides a
// minimal JSON-file key/value checkpoint store.
package store

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"sync"

	"github.com/lonion-1/kuvelon-vein/internal/guard/redact"
	"github.com/lonion-1/kuvelon-vein/internal/model"
)

// Writer streams model.Event values as one JSON object per line
// (vein-event.v1). URLs are scrubbed through the redact scrubber before
// anything is written, and each line is flushed immediately so a killed
// run still leaves a valid prefix. Safe for concurrent use.
type Writer struct {
	mu     sync.Mutex
	bw     *bufio.Writer
	scrub  *redact.Scrubber
	closed bool
}

// NewWriter wraps w (file or stdout) as a JSONL event sink.
func NewWriter(w io.Writer) *Writer {
	return &Writer{
		bw:    bufio.NewWriter(w),
		scrub: redact.Default(),
	}
}

// Write implements engine.Store.
func (w *Writer) Write(ctx context.Context, ev model.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Fail closed: an event whose URLs cannot be scrubbed is not written.
	var err error
	if ev.URL, err = w.scrub.ScrubURL(ev.URL); err != nil {
		return err
	}
	if ev.CanonicalURL, err = w.scrub.ScrubURL(ev.CanonicalURL); err != nil {
		return err
	}
	if ev.OriginURL != "" {
		if ev.OriginURL, err = w.scrub.ScrubURL(ev.OriginURL); err != nil {
			return err
		}
	}
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, err := w.bw.Write(line); err != nil {
		return err
	}
	if err := w.bw.WriteByte('\n'); err != nil {
		return err
	}
	return w.bw.Flush()
}

// Flush pushes any buffered bytes to the underlying writer.
func (w *Writer) Flush() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.bw.Flush()
}
