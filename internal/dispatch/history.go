package dispatch

import (
	"sync"
	"time"
)

type CycleRecord struct {
	At          time.Time
	State       string
	TotalKW     float64
	ThresholdKW float64
	Shave       bool
	Fill        bool
	Err         string
}

type History struct {
	mu      sync.Mutex
	records []CycleRecord
	limit   int
}

func NewHistory(limit int) *History {
	return &History{limit: limit}
}

func (h *History) Record(record CycleRecord) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, record)
	if h.limit > 0 && len(h.records) > h.limit {
		h.records = h.records[len(h.records)-h.limit:]
	}
}

func (h *History) Recent(n int) []CycleRecord {
	h.mu.Lock()
	defer h.mu.Unlock()
	if n <= 0 || n > len(h.records) {
		n = len(h.records)
	}
	out := make([]CycleRecord, n)
	copy(out, h.records[len(h.records)-n:])
	return out
}

func (h *History) Len() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.records)
}

func (h *History) Stats() map[string]int {
	h.mu.Lock()
	defer h.mu.Unlock()
	stats := map[string]int{"cycles": len(h.records)}
	for _, record := range h.records {
		if record.Shave {
			stats["shave"]++
		}
		if record.Fill {
			stats["fill"]++
		}
		if record.Err != "" {
			stats["failed"]++
		}
	}
	return stats
}
