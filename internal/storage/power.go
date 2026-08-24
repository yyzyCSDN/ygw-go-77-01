package storage

import (
	"context"
	"fmt"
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

func (c *Controller) applyMode(ctx context.Context, m Mode) error {
	if err := c.device.Apply(ctx, m); err != nil {
		return fmt.Errorf("device apply %s: %w", m, err)
	}
	return nil
}
