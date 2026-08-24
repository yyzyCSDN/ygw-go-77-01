package main

import (
	"context"
	"testing"
)

// Regression: a known line that has not reported a load yet must never
// panic the production dispatch cycle. runCycle mirrors the live
// dispatch loop (aggregate -> writeback -> build plan -> execute).
// With no line reporting, every known line is an "empty load"; the
// cycle must complete instead of dereferencing a nil entry and
// panicking the whole dispatch.
func TestRunCycleEmptyLinesNoPanic(t *testing.T) {
	app := BuildApp("")
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("dispatch cycle panicked on empty load: %v", r)
		}
	}()
	_ = app.loops.runCycle(context.Background())
}
