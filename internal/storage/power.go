package storage

import "context"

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
	_ = c.device.Apply(ctx, m)
	return nil
}
