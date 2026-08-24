package alarm

import (
	"context"
	"sync"
	"time"
)

type Event struct {
	Source  string
	Kind    string
	Message string
	At      time.Time
	Count   int
}

type Notifier interface {
	Notify(ctx context.Context, e Event) error
}

type Manager struct {
	mu       sync.Mutex
	dedup    *Deduplicator
	events   []Event
	notifier Notifier
}

func NewManager(dedup *Deduplicator, notifier Notifier) *Manager {
	return &Manager{dedup: dedup, notifier: notifier}
}

func (m *Manager) Raise(ctx context.Context, e Event) error {
	e.At = time.Now()
	if m.dedup.Seen(e) {
		return nil
	}
	m.dedup.Touch(e)
	m.mu.Lock()
	e.Count = len(m.events) + 1
	m.events = append(m.events, e)
	m.mu.Unlock()
	if m.notifier != nil {
		return m.notifier.Notify(ctx, e)
	}
	return nil
}

func (m *Manager) Events() []Event {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Event, len(m.events))
	copy(out, m.events)
	return out
}

func (m *Manager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.events)
}

func (m *Manager) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = nil
}

func (m *Manager) Last() (Event, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.events) == 0 {
		return Event{}, false
	}
	return m.events[len(m.events)-1], true
}
