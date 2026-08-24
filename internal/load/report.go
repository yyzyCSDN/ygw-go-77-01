package load

import (
	"context"
	"time"

	"campusmicrogrid/internal/dispatch"
)

type Collector struct {
	store *Store
	table *dispatch.Table
}

func NewCollector(store *Store, table *dispatch.Table) *Collector {
	return &Collector{store: store, table: table}
}

func (c *Collector) Report(ctx context.Context, r Reading) error {
	if r.At.IsZero() {
		r.At = time.Now()
	}
	if err := c.store.Apply(r); err != nil {
		return err
	}
	c.table.Apply(dispatch.LineEntry{
		Line:      r.Line,
		PowerKW:   r.PowerKW,
		Voltage:   r.Voltage,
		CurrentA:  r.CurrentA,
		UpdatedAt: r.At,
	})
	return nil
}

func (c *Collector) Store() *Store {
	return c.store
}

func (c *Collector) Table() *dispatch.Table {
	return c.table
}
