package alarm

import (
	"sync"
	"time"
)

type Deduplicator struct {
	mu     sync.Mutex
	seen   map[string]time.Time
	window time.Duration
}

func NewDeduplicator(window time.Duration) *Deduplicator {
	return &Deduplicator{
		seen:   make(map[string]time.Time),
		window: window,
	}
}

func (d *Deduplicator) Key(e Event) string {
	return e.Source + ":" + e.Kind + ":" + e.Message
}

func (d *Deduplicator) Seen(e Event) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	last, ok := d.seen[d.Key(e)]
	if !ok || time.Since(last) > d.window {
		return false
	}
	return true
}

func (d *Deduplicator) Touch(e Event) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.seen[d.Key(e)] = time.Now()
}

func (d *Deduplicator) Window() time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.window
}
