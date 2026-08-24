package load

import (
	"errors"
	"sync"
	"time"

	"campusmicrogrid/internal/dispatch"
)

var (
	errEmptyLine   = errors.New("load: empty line id")
	errUnknownLine = errors.New("load: unknown line id")
)

type Reading struct {
	Line     string
	PowerKW  float64
	Voltage  float64
	CurrentA float64
	At       time.Time
}

type LineLoad struct {
	Line      string
	PowerKW   float64
	Voltage   float64
	CurrentA  float64
	Count     int
	UpdatedAt time.Time
}

type Snapshot struct {
	Lines              []LineLoad
	TotalKW            float64
	ThresholdKW        float64
	ThresholdVersion   int
	ThresholdUpdatedAt time.Time
	GeneratedAt        time.Time
}

type Store struct {
	mu         sync.Mutex
	known      map[string]bool
	lines      map[string]*LineLoad
	order      []string
	slots      int
	slotCounts []int
}

func NewStore(known []string, slots int) *Store {
	s := &Store{
		known:      make(map[string]bool),
		lines:      make(map[string]*LineLoad),
		slots:      slots,
		slotCounts: make([]int, slots),
	}
	for _, line := range known {
		s.known[line] = true
		s.order = append(s.order, line)
	}
	return s
}

func (s *Store) Register(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.known[line] {
		return
	}
	s.known[line] = true
	s.order = append(s.order, line)
}

func (s *Store) Apply(r Reading) error {
	// Serialize concurrent reports: multiple lines are reported concurrently
	// by the meter loop and HTTP handlers. Without holding the lock around
	// the map mutation, goroutines stomp on each other and only the last
	// reported line survives, corrupting the dispatch table and the peak
	// shaving decision.
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Line == "" {
		return errEmptyLine
	}
	if !s.known[r.Line] {
		return errUnknownLine
	}
	// Merge into the existing per-line map rather than replacing it whole;
	// replacing the map drops every other line's latest reading on the floor.
	if cur, ok := s.lines[r.Line]; ok {
		cur.PowerKW = r.PowerKW
		cur.Voltage = r.Voltage
		cur.CurrentA = r.CurrentA
		cur.Count++
		cur.UpdatedAt = r.At
	} else {
		s.lines[r.Line] = &LineLoad{
			Line:      r.Line,
			PowerKW:   r.PowerKW,
			Voltage:   r.Voltage,
			CurrentA:  r.CurrentA,
			Count:     1,
			UpdatedAt: r.At,
		}
	}
	s.slotCounts[slotFor(r.Line, s.slots)]++
	return nil
}

func (s *Store) Line(id string) *LineLoad {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.known[id] {
		return nil
	}
	if entry, ok := s.lines[id]; ok {
		return entry
	}
	return &LineLoad{Line: id}
}

func (s *Store) AllLines() []*dispatch.LineEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*dispatch.LineEntry, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.lineEntryLocked(id))
	}
	return out
}

func (s *Store) lineEntryLocked(id string) *dispatch.LineEntry {
	if !s.known[id] {
		return nil
	}
	entry := s.lines[id]
	if entry == nil {
		return &dispatch.LineEntry{Line: id}
	}
	return &dispatch.LineEntry{
		Line:      entry.Line,
		PowerKW:   entry.PowerKW,
		Voltage:   entry.Voltage,
		CurrentA:  entry.CurrentA,
		Count:     entry.Count,
		UpdatedAt: entry.UpdatedAt,
	}
}

func (s *Store) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := Snapshot{GeneratedAt: time.Now()}
	for _, id := range s.order {
		entry := s.lineEntryLocked(id)
		if entry == nil {
			continue
		}
		snap.Lines = append(snap.Lines, LineLoad{
			Line:      entry.Line,
			PowerKW:   entry.PowerKW,
			Voltage:   entry.Voltage,
			CurrentA:  entry.CurrentA,
			Count:     entry.Count,
			UpdatedAt: entry.UpdatedAt,
		})
		snap.TotalKW += entry.PowerKW
	}
	return snap
}

func (s *Store) TotalKW() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0.0
	for _, entry := range s.lines {
		total += entry.PowerKW
	}
	return total
}

func (s *Store) KnownLines() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.order))
	copy(out, s.order)
	return out
}

func (s *Store) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.lines)
}

func (s *Store) SlotCounts() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]int, len(s.slotCounts))
	copy(out, s.slotCounts)
	return out
}

func (s *Store) Has(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.known[id]
}

func (s *Store) EmptyCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, id := range s.order {
		if _, ok := s.lines[id]; !ok {
			count++
		}
	}
	return count
}
