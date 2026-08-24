package meter

import (
	"sync"
	"time"
)

type Registry struct {
	mu     sync.Mutex
	next   int
	open   int
	closed int
	active map[int]*Conn
	oldest time.Time
}

func NewRegistry() *Registry {
	return &Registry{active: make(map[int]*Conn)}
}

func (r *Registry) Register(c *Conn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.next++
	c.id = r.next
	c.reg = r
	r.open++
	r.active[c.id] = c
	opened := c.OpenedAt()
	if r.oldest.IsZero() || opened.Before(r.oldest) {
		r.oldest = opened
	}
}

func (r *Registry) release(c *Conn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.active[c.id]; !ok {
		return
	}
	delete(r.active, c.id)
	r.closed++
}

func (r *Registry) OpenCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.open
}

func (r *Registry) CloseCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.closed
}

func (r *Registry) ActiveCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.active)
}

func (r *Registry) Total() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.open
}

func (r *Registry) ActiveAge() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.oldest.IsZero() {
		return 0
	}
	return time.Since(r.oldest)
}
