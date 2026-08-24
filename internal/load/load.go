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
	if r.Line == "" {
		return errEmptyLine
	}
	if !s.known[r.Line] {
		return errUnknownLine
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	prev, ok := s.lines[r.Line]
	count := 1
	if ok {
		count = prev.Count + 1
	}
	s.lines[r.Line] = &LineLoad{
		Line:      r.Line,
		PowerKW:   r.PowerKW,
		Voltage:   r.Voltage,
		CurrentA:  r.CurrentA,
		Count:     count,
		UpdatedAt: r.At,
	}
	s.slotCounts[slotFor(r.Line, s.slots)]++
	return nil
}

func (s *Store) Line(id string) *LineLoad {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry, ok := s.lines[id]; ok {
		return entry
	}
	// A known line that has not reported yet is an explicit empty load
	// (zero power) rather than a nil pointer, so callers can never
	// dereference a missing load into a panic.
	if s.known[id] {
		return &LineLoad{Line: id}
	}
	return nil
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
	if entry, ok := s.lines[id]; ok {
		return &dispatch.LineEntry{
			Line:      entry.Line,
			PowerKW:   entry.PowerKW,
			Voltage:   entry.Voltage,
			CurrentA:  entry.CurrentA,
			Count:     entry.Count,
			UpdatedAt: entry.UpdatedAt,
		}
	}
	// A known line without a reported load is an explicit empty entry
	// (zero power) rather than nil, so downstream dispatch can safely
	// dereference it without panicking.
	if s.known[id] {
		return &dispatch.LineEntry{Line: id}
	}
	return nil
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
