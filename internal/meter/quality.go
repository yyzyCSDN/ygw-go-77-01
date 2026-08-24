package meter

import (
	"errors"
	"sync"
)

var (
	ErrBadVoltage = errors.New("meter: voltage out of range")
	ErrBadPower   = errors.New("meter: power out of range")
)

type Quality struct {
	mu       sync.Mutex
	voltage  float64
	minPower float64
	maxPower float64
	rejected int
	lastErr  string
}

func NewQuality(voltage, minPower, maxPower float64) *Quality {
	return &Quality{
		voltage:  voltage,
		minPower: minPower,
		maxPower: maxPower,
	}
}

func (q *Quality) Check(r Reading) error {
	if r.Voltage <= 0 || r.Voltage > q.voltage*1.2 {
		return ErrBadVoltage
	}
	if r.PowerKW < q.minPower || r.PowerKW > q.maxPower {
		return ErrBadPower
	}
	return nil
}

func (q *Quality) Reject(reason string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.rejected++
	q.lastErr = reason
}

func (q *Quality) Rejected() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.rejected
}

func (q *Quality) LastError() string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.lastErr
}
