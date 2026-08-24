package grid

type BreakerStatus struct {
	Breaker string
	Closed  bool
	Ops     int
}

func (c *Controller) BreakerStatus() []BreakerStatus {
	ids := c.gear.Breakers()
	out := make([]BreakerStatus, 0, len(ids))
	for _, id := range ids {
		out = append(out, BreakerStatus{
			Breaker: id,
			Closed:  c.gear.IsClosed(id),
			Ops:     c.gear.OpCount(id),
		})
	}
	return out
}

func (c *Controller) OpCount() int {
	return len(c.gear.Ops())
}
