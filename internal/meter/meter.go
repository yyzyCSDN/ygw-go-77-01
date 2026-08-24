package meter

import (
	"context"
	"sync"
	"time"
)

type Reading struct {
	Address  string
	Line     string
	PowerKW  float64
	Voltage  float64
	CurrentA float64
	At       time.Time
}

type Source interface {
	Open(ctx context.Context, addr string) (*Conn, error)
	Read(ctx context.Context, conn *Conn) (Reading, error)
}

type Collector struct {
	reg           *Registry
	src           Source
	quality       *Quality
	mu            sync.Mutex
	buf           []Reading
	closeFailures int
}

func NewCollector(reg *Registry, src Source, quality *Quality) *Collector {
	return &Collector{reg: reg, src: src, quality: quality}
}

func (c *Collector) Poll(ctx context.Context, addr string) (Reading, error) {
	conn, err := c.src.Open(ctx, addr)
	if err != nil {
		return Reading{}, err
	}
	c.reg.Register(conn)
	defer c.closeConn(conn)
	reading, err := c.src.Read(ctx, conn)
	if err != nil {
		return Reading{}, err
	}
	if c.quality != nil {
		if err := c.quality.Check(reading); err != nil {
			c.quality.Reject(err.Error())
			return Reading{}, err
		}
	}
	return c.recordReading(reading), nil
}

func (c *Collector) closeConn(conn *Conn) {
	if conn.Closed() {
		return
	}
	if err := conn.Close(); err != nil {
		c.mu.Lock()
		c.closeFailures++
		c.mu.Unlock()
	}
}

func (c *Collector) recordReading(reading Reading) Reading {
	c.mu.Lock()
	c.buf = append(c.buf, reading)
	c.mu.Unlock()
	return reading
}

func (c *Collector) CloseFailures() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closeFailures
}

func (c *Collector) Readings() []Reading {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Reading, len(c.buf))
	copy(out, c.buf)
	return out
}

func (c *Collector) Registry() *Registry {
	return c.reg
}
