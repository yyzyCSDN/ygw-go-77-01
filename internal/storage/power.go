package storage

import (
	"context"
	"time"
)

func validateTransition(from, to Mode) error {
	if from == to {
		return nil
	}
	if from == ModeCharge && to == ModeDischarge {
		return ErrInvalidTransition
	}
	if from == ModeDischarge && to == ModeCharge {
		return ErrInvalidTransition
	}
	return nil
}

func powerFor(m Mode, capacity float64) float64 {
	switch m {
	case ModeCharge:
		return capacity * 0.3
	case ModeDischarge:
		return capacity * 0.5
	default:
		return 0
	}
}

// applyMode drives the underlying device into mode m and returns any error
// reported by it. The caller owns retry and state reconciliation: a nil error
// is the only signal that the device actually accepted the switch.
func (c *Controller) applyMode(ctx context.Context, m Mode) error {
	return c.device.Apply(ctx, m)
}

// sleepForRetry pauses for delay before the next switch attempt. It returns
// false when ctx is already cancelled so callers stop retrying once the
// dispatch cycle is aborted, instead of dragging a dead context along.
func sleepForRetry(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		select {
		case <-ctx.Done():
			return false
		default:
			return true
		}
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
