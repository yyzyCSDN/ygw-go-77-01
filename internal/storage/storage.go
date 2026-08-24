package storage

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"campusmicrogrid/internal/alarm"
)

type Mode int

const (
	ModeIdle Mode = iota
	ModeCharge
	ModeDischarge
)

func (m Mode) String() string {
	switch m {
	case ModeCharge:
		return "charging"
	case ModeDischarge:
		return "discharging"
	default:
		return "idle"
	}
}

var ErrInvalidTransition = errors.New("storage: invalid mode transition")

type Device interface {
	Apply(ctx context.Context, m Mode) error
	Ack(ctx context.Context) bool
}

type Controller struct {
	mu       sync.Mutex
	device   Device
	mode     Mode
	power    float64
	capacity float64
	soc      float64
	alarms   *alarm.Manager
	profile  *Profile
	ackWaits int
}

func NewController(device Device, capacity float64, alarms *alarm.Manager) *Controller {
	return &Controller{
		device:   device,
		capacity: capacity,
		soc:      50,
		alarms:   alarms,
		profile:  NewProfile(240, 400),
	}
}

// SetMode serializes the complete mode switch: transition validation,
// device application and the in-memory state commit all run under c.mu.
// This guarantees that concurrent callers (e.g. the dispatch loop driving a
// discharge while an operator request drives a charge) cannot interleave
// between the validate and commit steps. Without this, two callers both read
// the stale "current" mode, conflicting charge<->discharge transitions bypass
// validateTransition, and c.mode/c.power are torn by overlapping writes.
func (c *Controller) SetMode(ctx context.Context, m Mode) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	current := c.mode
	if err := validateTransition(current, m); err != nil {
		return err
	}
	if err := c.applyMode(ctx, m); err != nil {
		c.alarms.Raise(ctx, alarm.Event{
			Source:  "storage",
			Kind:    "switch-failure",
			Message: err.Error(),
		})
		return fmt.Errorf("storage switch failed: %w", err)
	}
	c.mode = m
	c.power = powerFor(m, c.capacity)
	return nil
}

// State returns the current mode and power under c.mu so that readers never
// observe a half-applied switch.
func (c *Controller) State() (Mode, float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mode, c.power
}

func (c *Controller) SoC() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.soc
}

func (c *Controller) ApplyCharge(ctx context.Context, kw float64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.mode != ModeCharge {
		return errors.New("storage: not charging")
	}
	if kw < 0 {
		return errors.New("storage: negative charge power")
	}
	c.soc += kw / c.capacity * 100
	if c.soc > 100 {
		c.soc = 100
	}
	return nil
}

func (c *Controller) ApplyDischarge(ctx context.Context, kw float64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.mode != ModeDischarge {
		return errors.New("storage: not discharging")
	}
	if kw < 0 {
		return errors.New("storage: negative discharge power")
	}
	c.soc -= kw / c.capacity * 100
	if c.soc < 0 {
		c.soc = 0
	}
	return nil
}

func (c *Controller) Capacity() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.capacity
}

func (c *Controller) Ack(ctx context.Context) bool {
	c.mu.Lock()
	c.ackWaits++
	c.mu.Unlock()
	select {
	case <-ctx.Done():
		return false
	default:
		return c.device.Ack(ctx)
	}
}

func (c *Controller) AckWaits() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ackWaits
}
