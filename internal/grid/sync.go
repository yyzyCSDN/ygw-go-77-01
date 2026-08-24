package grid

import (
	"context"
	"errors"
	"sync"
	"time"
)

var ErrPhaseSyncTimeout = errors.New("grid: phase sync timeout")

type PhaseSync struct {
	mu      sync.Mutex
	timeout time.Duration
	aligned bool
	lastErr error
}

func NewPhaseSync(timeout time.Duration) *PhaseSync {
	return &PhaseSync{timeout: timeout}
}

func (p *PhaseSync) MarkAligned() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.aligned = true
}

func (p *PhaseSync) Aligned() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.aligned
}

func (p *PhaseSync) LastError() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lastErr
}

func (p *PhaseSync) Wait(ctx context.Context) error {
	timer := time.NewTimer(p.timeout)
	defer timer.Stop()
	for {
		p.mu.Lock()
		aligned := p.aligned
		p.mu.Unlock()
		if aligned {
			return nil
		}
		select {
		case <-ctx.Done():
			p.mu.Lock()
			p.lastErr = ctx.Err()
			p.mu.Unlock()
			return ctx.Err()
		case <-timer.C:
			p.mu.Lock()
			aligned = p.aligned
			p.mu.Unlock()
			if aligned {
				return nil
			}
			p.mu.Lock()
			p.lastErr = ErrPhaseSyncTimeout
			p.mu.Unlock()
			return ErrPhaseSyncTimeout
		case <-time.After(10 * time.Millisecond):
		}
	}
}
