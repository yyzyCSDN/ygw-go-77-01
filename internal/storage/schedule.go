package storage

import (
	"context"
	"errors"
	"sync"
)

var ErrScheduleBusy = errors.New("storage: schedule queue is busy")

type Scheduler struct {
	mu    sync.Mutex
	queue []Mode
	ctrl  *Controller
}

func NewScheduler(ctrl *Controller) *Scheduler {
	return &Scheduler{ctrl: ctrl}
}

func (s *Scheduler) Enqueue(m Mode) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.queue) >= 4 {
		return ErrScheduleBusy
	}
	s.queue = append(s.queue, m)
	return nil
}

func (s *Scheduler) Drain(ctx context.Context) error {
	for {
		s.mu.Lock()
		if len(s.queue) == 0 {
			s.mu.Unlock()
			return nil
		}
		next := s.queue[0]
		s.queue = s.queue[1:]
		s.mu.Unlock()
		if err := s.ctrl.SetMode(ctx, next); err != nil {
			return err
		}
	}
}

func (s *Scheduler) Pending() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.queue)
}

func (s *Scheduler) Peek() (Mode, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.queue) == 0 {
		return ModeIdle, false
	}
	return s.queue[0], true
}
