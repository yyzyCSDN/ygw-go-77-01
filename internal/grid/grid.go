package grid

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"campusmicrogrid/internal/alarm"
)

type GridState int

const (
	StateGridConnected GridState = iota
	StateIslanded
	StateResyncing
)

func (s GridState) String() string {
	switch s {
	case StateIslanded:
		return "islanded"
	case StateResyncing:
		return "resyncing"
	default:
		return "grid-connected"
	}
}

type BreakerOp struct {
	Breaker string
	Action  string
	At      time.Time
}

type SwitchGear struct {
	mu      sync.Mutex
	known   map[string]bool
	state   map[string]bool
	ops     []BreakerOp
	summary map[string]int
}

func NewSwitchGear(breakers []string) *SwitchGear {
	g := &SwitchGear{
		known:   make(map[string]bool),
		state:   make(map[string]bool),
		summary: make(map[string]int),
	}
	for _, b := range breakers {
		g.known[b] = true
		g.state[b] = true
	}
	return g
}

func (g *SwitchGear) Open(id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.known[id] {
		return fmt.Errorf("grid: unknown breaker %s", id)
	}
	if !g.state[id] {
		return nil
	}
	g.state[id] = false
	g.recordLocked(id, "open")
	return nil
}

func (g *SwitchGear) Close(id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.known[id] {
		return fmt.Errorf("grid: unknown breaker %s", id)
	}
	if g.state[id] {
		return nil
	}
	g.state[id] = true
	g.recordLocked(id, "close")
	return nil
}

func (g *SwitchGear) recordLocked(id, action string) {
	g.ops = append(g.ops, BreakerOp{Breaker: id, Action: action, At: time.Now()})
	g.summary[id]++
}

func (g *SwitchGear) Ops() []BreakerOp {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]BreakerOp, len(g.ops))
	copy(out, g.ops)
	return out
}

func (g *SwitchGear) IsClosed(id string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.state[id]
}

func (g *SwitchGear) OpCount(id string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.summary[id]
}

func (g *SwitchGear) Breakers() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]string, 0, len(g.known))
	for id := range g.known {
		out = append(out, id)
	}
	return out
}

type Sync interface {
	Wait(ctx context.Context) error
}

type Controller struct {
	mu           sync.Mutex
	state        GridState
	gear         *SwitchGear
	sync         Sync
	alarms       *alarm.Manager
	sourceOK     bool
	syncAttempts int
}

func NewController(gear *SwitchGear, s Sync, alarms *alarm.Manager) *Controller {
	return &Controller{
		state:    StateGridConnected,
		gear:     gear,
		sync:     s,
		alarms:   alarms,
		sourceOK: true,
	}
}

func (c *Controller) Island(ctx context.Context, breakers []string) error {
	c.mu.Lock()
	c.state = StateIslanded
	c.mu.Unlock()
	for _, b := range breakers {
		if err := c.gear.Open(b); err != nil {
			return err
		}
	}
	c.alarms.Raise(ctx, alarm.Event{
		Source:  "grid",
		Kind:    "island",
		Message: "microgrid switched to island mode",
	})
	return nil
}

func (c *Controller) Reconnect(ctx context.Context, breakers []string) error {
	c.mu.Lock()
	if c.state != StateIslanded {
		c.mu.Unlock()
		return errors.New("grid: not islanded")
	}
	c.state = StateResyncing
	c.syncAttempts++
	c.mu.Unlock()
	if err := c.sync.Wait(ctx); err != nil {
		c.alarms.Raise(ctx, alarm.Event{
			Source:  "grid",
			Kind:    "sync-failure",
			Message: err.Error(),
		})
		c.mu.Lock()
		c.state = StateIslanded
		c.mu.Unlock()
		return fmt.Errorf("grid resync failed: %w", err)
	}
	c.mu.Lock()
	c.state = StateGridConnected
	c.mu.Unlock()
	for _, b := range breakers {
		if err := c.gear.Close(b); err != nil {
			return err
		}
	}
	c.alarms.Raise(ctx, alarm.Event{
		Source:  "grid",
		Kind:    "reconnect",
		Message: "microgrid reconnected to grid",
	})
	return nil
}

func (c *Controller) State() GridState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

func (c *Controller) SourceOK() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sourceOK
}

func (c *Controller) SetSource(ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sourceOK = ok
}

func (c *Controller) SyncAttempts() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.syncAttempts
}

func (c *Controller) CanShave(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != StateGridConnected {
		return false
	}
	return c.gear.IsClosed(id)
}

func (c *Controller) Shave(ctx context.Context, cut []string) error {
	for _, id := range cut {
		if err := c.gear.Open(id); err != nil {
			return err
		}
	}
	return nil
}
