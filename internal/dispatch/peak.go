package dispatch

import (
	"sync"
	"time"
)

type PeakConfig struct {
	mu        sync.Mutex
	threshold float64
	version   int
	updatedAt time.Time
}

func NewPeakConfig(threshold float64) *PeakConfig {
	return &PeakConfig{threshold: threshold, version: 1, updatedAt: time.Now()}
}

func (p *PeakConfig) Set(kw float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.threshold = kw
	p.version++
	p.updatedAt = time.Now()
}

func (p *PeakConfig) Current() (float64, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.threshold, p.version
}

func (p *PeakConfig) UpdatedAt() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.updatedAt
}
