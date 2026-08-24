package load_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"campusmicrogrid/internal/dispatch"
	"campusmicrogrid/internal/load"
)

func TestLoadConcurrentReportNoLoss(t *testing.T) {
	store := load.NewStore([]string{"L1", "L2", "L3", "L4"}, 4)
	table := dispatch.NewTable()
	collector := load.NewCollector(store, table)
	now := time.Now()
	lines := []string{"L1", "L2", "L3", "L4"}
	var wg sync.WaitGroup
	for i, line := range lines {
		wg.Add(1)
		go func(line string, power float64) {
			defer wg.Done()
			_ = collector.Report(context.Background(), load.Reading{
				Line:    line,
				PowerKW: power,
				Voltage: 220,
				At:      now,
			})
		}(line, float64(100+i))
	}
	wg.Wait()
	seen := make(map[string]bool)
	for _, entry := range store.AllLines() {
		if entry != nil {
			seen[entry.Line] = true
		}
	}
	for _, line := range lines {
		if !seen[line] {
			t.Fatalf("store lost line %s after concurrent reports", line)
		}
	}
	seenTable := make(map[string]bool)
	for _, entry := range table.AllLines() {
		seenTable[entry.Line] = true
	}
	for _, line := range lines {
		if !seenTable[line] {
			t.Fatalf("dispatch table lost line %s after concurrent reports", line)
		}
	}
	if store.TotalKW() <= 0 {
		t.Fatalf("total load = %v, want positive", store.TotalKW())
	}
}
