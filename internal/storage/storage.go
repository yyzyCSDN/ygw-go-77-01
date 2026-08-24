package storage

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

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

// ErrSwitchFailed is returned when the storage device rejects a mode switch
// after all retry attempts are exhausted. The caller (dispatch) must surface
// this so the system stops reporting a discharge that never happened.
var ErrSwitchFailed = errors.New("storage: mode switch failed")

type Device interface {
	Apply(ctx context.Context, m Mode) error
	Ack(ctx context.Context) bool
}

// RetryConfig tunes the switch retry policy used by SetMode.
type RetryConfig struct {
	Attempts  int
	Interval  time.Duration
}

// DefaultRetry drives a short bounded retry so transient PCS rejections
// during peak shaving self-heal instead of leaving the late peak on grid.
var DefaultRetry = RetryConfig{Attempts: 3, Interval: 100 * time.Millisecond}

type Controller struct {
	mu        sync.Mutex
	device    Device
	mode      Mode
	power     float64
	capacity  float64
	soc       float64
	alarms    *alarm.Manager
	profile   *Profile
	ackWaits  int
	retry     RetryConfig
	// pending tracks a mode that SetMode applied but whose device-side
	// confirmation has not yet arrived. RevertUnconfirmed uses it to roll the
	// reported state back when the PCS accepts a command yet never executes
	// it (Ack false/timeout) — the late-peak "shows switched, no discharge".
	pending *pendingMode
}

// pendingMode remembers what the controller reported before an unconfirmed
// switch so it can be restored: priorMode is the state the dashboard should
// fall back to, and appliedMode is the one the device was (supposedly) driven
// into but never confirmed.
type pendingMode struct {
	priorMode  Mode
	priorPower float64
	appliedMode Mode
}

func NewController(device Device, capacity float64, alarms *alarm.Manager) *Controller {
	return &Controller{
		device:   device,
		capacity: capacity,
		soc:      50,
		alarms:   alarms,
		profile:  NewProfile(240, 400),
		retry:    DefaultRetry,
	}
}

// SetRetry overrides the switch retry policy. Passing zero attempts falls
// back to the default so the controller never silently gives up on a switch.
func (c *Controller) SetRetry(r RetryConfig) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r.Attempts <= 0 {
		r = DefaultRetry
	}
	c.retry = r
}

// SetMode drives the storage device into mode m. On a device rejection it
// retries a bounded number of times before surfacing ErrSwitchFailed and
// raising an alarm; the controller's reported mode only advances once a
// switch is actually accepted, so callers never observe a discharge that
// the PCS never executed.
func (c *Controller) SetMode(ctx context.Context, m Mode) error {
	c.mu.Lock()
	current := c.mode
	retry := c.retry
	c.mu.Unlock()
	if err := validateTransition(current, m); err != nil {
		return err
	}

	var lastErr error
	for attempt := 1; attempt <= retry.Attempts; attempt++ {
		if err := c.applyMode(ctx, m); err == nil {
			c.mu.Lock()
			// Record the just-applied mode as unconfirmed so the dispatch
			// settle step can roll it back if the PCS never acks it. This is
			// what stops a phantom "discharging" from surviving an Ack
			// timeout: the dashboard only keeps the new mode once Confirm
			// clears it, otherwise RevertUnconfirmed restores the prior one.
			c.pending = &pendingMode{
				priorMode:   current,
				priorPower:  c.power,
				appliedMode: m,
			}
			c.mode = m
			c.power = powerFor(m, c.capacity)
			c.mu.Unlock()
			return nil
		} else {
			lastErr = err
		}
		// Back off before the next attempt, unless this was the last one.
		if attempt < retry.Attempts && !sleepForRetry(ctx, retry.Interval) {
			break // dispatch cycle cancelled mid-retry
		}
	}

	// Switch failed after retries: report honestly and keep the prior mode
	// so /storage/state reflects reality instead of a phantom discharge.
	c.raiseSwitchFailure(ctx, m, lastErr)
	return fmt.Errorf("%w: %s -> %s: %v", ErrSwitchFailed, current, m, lastErr)
}

// Confirm clears the unconfirmed-switch marker. Dispatch must call it once
// the device Ack succeeds, which is the only signal that the PCS actually
// executed the discharge — without it RevertUnconfirmed would still roll back
// to the prior mode.
func (c *Controller) Confirm() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pending = nil
}

// RevertUnconfirmed rolls the controller back to its pre-switch mode and
// power after a mode switch whose device Ack never arrived — i.e. the PCS
// accepted the command (Apply returned nil) but never actually discharged.
// It raises a switch-failure alarm so the late-peak failure is visible to
// operators instead of being swallowed as a bare ack timeout, and returns
// true when a pending mode was actually reverted (false when there was
// nothing unconfirmed to roll back).
func (c *Controller) RevertUnconfirmed(ctx context.Context) bool {
	c.mu.Lock()
	pending := c.pending
	if pending == nil {
		c.mu.Unlock()
		return false
	}
	c.mode = pending.priorMode
	c.power = pending.priorPower
	c.pending = nil
	c.mu.Unlock()
	c.raiseSwitchFailure(ctx, pending.appliedMode, ErrUnconfirmedSwitch)
	return true
}

// ErrUnconfirmedSwitch is the cause attached to a switch-failure alarm when
// the device accepted a mode command but never confirmed it took effect.
var ErrUnconfirmedSwitch = errors.New("storage: mode switch not confirmed by device")

// raiseSwitchFailure emits a deduplicated alarm for a rejected mode switch.
// The alarm is what makes a late-peak discharge failure visible to operators
// instead of being silently swallowed.
func (c *Controller) raiseSwitchFailure(ctx context.Context, m Mode, cause error) {
	if c.alarms == nil {
		return
	}
	_ = c.alarms.Raise(ctx, alarm.Event{
		Source:  "storage",
		Kind:    "switch-failure",
		Message: fmt.Sprintf("switch to %s failed: %v", m, cause),
	})
}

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
