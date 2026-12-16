package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Event represents a live workspace mutation published over SSE.
type Event struct {
	Type      string    `json:"type"`
	Path      string    `json:"path,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// EventBroker fans out live events to active SSE subscribers without blocking writers.
type EventBroker struct {
	mu   sync.RWMutex
	subs map[chan Event]struct{}
}

// NewEventBroker constructs an EventBroker.
func NewEventBroker() *EventBroker {
	return &EventBroker{
		subs: make(map[chan Event]struct{}),
	}
}

// Subscribe registers a buffered event channel and returns an unsubscribe cleanup function.
func (b *EventBroker) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 16)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()

	return ch, func() {
		b.mu.Lock()
		if _, ok := b.subs[ch]; ok {
			delete(b.subs, ch)
			close(ch)
		}
		b.mu.Unlock()
	}
}

// Publish broadcasts an event to all subscribers (non-blocking).
func (b *EventBroker) Publish(eventType, relPath string) {
	evt := Event{
		Type:      eventType,
		Path:      relPath,
		Timestamp: time.Now().UTC(),
	}
	b.mu.RLock()
	for ch := range b.subs {
		select {
		case ch <- evt:
		default:
		}
	}
	b.mu.RUnlock()
}

// StartFileWatcher polls managed harness/spec files and emits fs_changed when fingerprints change.
func StartFileWatcher(ctx context.Context, rootDir string, interval time.Duration, broker *EventBroker) {
	if broker == nil || rootDir == "" {
		return
	}
	if interval <= 0 {
		interval = 2 * time.Second
	}

	last := computeWatchedFingerprint(rootDir)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			current := computeWatchedFingerprint(rootDir)
			if current != last {
				last = current
				broker.Publish("fs_changed", "")
			}
		}
	}
}

func computeWatchedFingerprint(rootDir string) string {
	var records []string

	for _, dir := range []string{".agents", ".sophiacode"} {
		base := filepath.Join(rootDir, dir)
		_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			info, statErr := d.Info()
			if statErr != nil {
				return nil
			}
			rel, _ := filepath.Rel(rootDir, p)
			records = append(records, fmt.Sprintf("%s|%t|%d|%d",
				filepath.ToSlash(rel), d.IsDir(), info.Size(), info.ModTime().UnixNano()))
			return nil
		})
	}

	for _, file := range []string{".mcp.json", "AGENTS.md", "CLAUDE.md", ".cursorrules"} {
		full := filepath.Join(rootDir, file)
		if info, err := os.Stat(full); err == nil {
			records = append(records, fmt.Sprintf("%s|%d|%d",
				file, info.Size(), info.ModTime().UnixNano()))
		}
	}

	sort.Strings(records)
	sum := sha256.Sum256([]byte(fmt.Sprint(records)))
	return hex.EncodeToString(sum[:])
}
