package load

import (
	"context"
	"sync"
	"testing"
	"time"

	"campusmicrogrid/internal/dispatch"
)

// TestStressConcurrentReportAndWriteback mimics the production hazard:
// many goroutines report distinct lines concurrently while a dispatch
// cycle runs Aggregator.Writeback in parallel. The dispatch table must
// never collapse to a single line and the race detector must stay clean.
func TestStressConcurrentReportAndWriteback(t *testing.T) {
	const lines = 16
	known := make([]string, 0, lines)
	for i := 0; i < lines; i++ {
		known = append(known, "L"+string(rune('A'+i)))
	}
	now := time.Now()

	store := NewStore(known, 8)
	table := dispatch.NewTable()
	collector := NewCollector(store, table)
	peaks := dispatch.NewPeakConfig(100000)
	agg := NewAggregator(store, peaks)

	var wg sync.WaitGroup
	stop := make(chan struct{})

	// Dispatch cycle: Aggregate + Writeback concurrently with reports.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				snap := agg.Aggregate()
				agg.Writeback(table, snap)
			}
		}
	}()

	// Concurrent reporters: each goroutine hammers its own line.
	reportWg := sync.WaitGroup{}
	for _, line := range known {
		reportWg.Add(1)
		go func(line string) {
			defer reportWg.Done()
			for j := 0; j < 200; j++ {
				if err := collector.Report(context.Background(), Reading{
					Line:    line,
					PowerKW: 100,
					At:      now.Add(time.Duration(j) * time.Millisecond),
				}); err != nil {
					t.Errorf("report %s: %v", line, err)
					return
				}
			}
		}(line)
	}
	reportWg.Wait()
	close(stop)
	wg.Wait()

	if got := store.Count(); got != lines {
		t.Fatalf("store count = %d, want %d (lines lost)", got, lines)
	}
	if got := table.Count(); got != lines {
		t.Fatalf("table count = %d, want %d (dispatch table lost lines)", got, lines)
	}
	for _, line := range known {
		if _, ok := table.Entry(line); !ok {
			t.Fatalf("line %s missing from dispatch table after concurrent reports", line)
		}
	}
}
