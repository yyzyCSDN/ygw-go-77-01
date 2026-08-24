package meter

import "time"

type Conn struct {
	addr     string
	id       int
	closed   bool
	reg      *Registry
	openedAt time.Time
}

func NewConn(addr string) *Conn {
	return &Conn{addr: addr, openedAt: time.Now()}
}

func (c *Conn) Addr() string {
	return c.addr
}

func (c *Conn) ID() int {
	return c.id
}

func (c *Conn) OpenedAt() time.Time {
	return c.openedAt
}

func (c *Conn) Closed() bool {
	return c.closed
}

func (c *Conn) Close() error {
	if c == nil || c.closed {
		return nil
	}
	c.closed = true
	if c.reg != nil {
		c.reg.release(c)
	}
	return nil
}
