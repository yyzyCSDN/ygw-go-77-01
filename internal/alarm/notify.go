package alarm

import (
	"context"
	"sync"
)

type LogNotifier struct {
	mu     sync.Mutex
	buffer []Event
}

func NewLogNotifier() *LogNotifier {
	return &LogNotifier{}
}

func (n *LogNotifier) Notify(ctx context.Context, e Event) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.buffer = append(n.buffer, e)
	return nil
}

func (n *LogNotifier) Len() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.buffer)
}

func (n *LogNotifier) Buffer() []Event {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make([]Event, len(n.buffer))
	copy(out, n.buffer)
	return out
}
