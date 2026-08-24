package pv

import (
	"context"
	"errors"
	"sync"
)

var ErrInvalidOutput = errors.New("pv: invalid output power")

type Controller struct {
	mu     sync.Mutex
	output float64
	rated  float64
}

func NewController(rated float64) *Controller {
	return &Controller{rated: rated}
}

func (c *Controller) SetOutput(ctx context.Context, kw float64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if kw < 0 {
		return ErrInvalidOutput
	}
	if kw > c.rated {
		kw = c.rated
	}
	c.output = kw
	return nil
}

func (c *Controller) Output() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.output
}

func (c *Controller) Rated() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rated
}

func (c *Controller) Available() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rated - c.output
}
