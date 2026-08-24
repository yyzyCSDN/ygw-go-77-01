package load

import (
	"time"

	"campusmicrogrid/internal/dispatch"
)

type ThresholdReader interface {
	Current() (float64, int)
	UpdatedAt() time.Time
}

type Aggregator struct {
	store *Store
	peaks ThresholdReader
}

func NewAggregator(store *Store, peaks ThresholdReader) *Aggregator {
	return &Aggregator{store: store, peaks: peaks}
}

func (a *Aggregator) Aggregate() Snapshot {
	threshold, version := a.peaks.Current()
	updated := a.peaks.UpdatedAt()
	snap := a.store.Snapshot()
	snap.ThresholdKW = threshold
	snap.ThresholdVersion = version
	snap.ThresholdUpdatedAt = updated
	return snap
}

func (a *Aggregator) ThresholdUpdated() time.Time {
	return a.peaks.UpdatedAt()
}

func (a *Aggregator) Writeback(table *dispatch.Table, snap Snapshot) {
	delta := a.deltaSince(snap)
	table.ApplyDelta(delta)
	table.ApplySnapshot(a.snapshotEntries(snap))
}

func (a *Aggregator) snapshotEntries(snap Snapshot) []dispatch.LineEntry {
	entries := make([]dispatch.LineEntry, 0, len(snap.Lines))
	for _, line := range snap.Lines {
		entries = append(entries, dispatch.LineEntry{
			Line:      line.Line,
			PowerKW:   line.PowerKW,
			Voltage:   line.Voltage,
			CurrentA:  line.CurrentA,
			Count:     line.Count,
			UpdatedAt: line.UpdatedAt,
		})
	}
	return entries
}

func (a *Aggregator) deltaSince(snap Snapshot) []dispatch.LineEntry {
	latest := a.store.Snapshot()
	byLine := make(map[string]LineLoad, len(snap.Lines))
	for _, line := range snap.Lines {
		byLine[line.Line] = line
	}
	var delta []dispatch.LineEntry
	for _, line := range latest.Lines {
		old, ok := byLine[line.Line]
		if ok && !line.UpdatedAt.After(old.UpdatedAt) {
			continue
		}
		delta = append(delta, dispatch.LineEntry{
			Line:      line.Line,
			PowerKW:   line.PowerKW,
			Voltage:   line.Voltage,
			CurrentA:  line.CurrentA,
			Count:     line.Count,
			UpdatedAt: line.UpdatedAt,
		})
	}
	return delta
}
