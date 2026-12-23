package discussions

import (
	"context"
	"sync"
	"sync/atomic"
)

type subscriber struct {
	out      chan socketEvent
	stop     context.CancelFunc
	overflow atomic.Bool
}

type subscriptions struct {
	mu     sync.RWMutex
	peers  map[string]map[*subscriber]struct{}
	closed bool
	active sync.WaitGroup
}

func (s *subscriptions) subscribe(thread string, p *subscriber) func() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil
	}

	if s.peers == nil {
		s.peers = make(map[string]map[*subscriber]struct{})
	}

	if s.peers[thread] == nil {
		s.peers[thread] = make(map[*subscriber]struct{})
	}

	s.peers[thread][p] = struct{}{}
	s.active.Add(1)

	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		delete(s.peers[thread], p)

		if len(s.peers[thread]) == 0 {
			delete(s.peers, thread)
		}

		s.active.Done()
	}
}

func (s *subscriptions) publish(sender *subscriber, event socketEvent) {
	if event.ThreadID == "" || event.ThreadID == "0" {
		return
	}

	s.mu.RLock()

	peers := make([]*subscriber, 0, len(s.peers[event.ThreadID]))
	for p := range s.peers[event.ThreadID] {
		if p != sender {
			peers = append(peers, p)
		}
	}

	s.mu.RUnlock()

	for _, p := range peers {
		select {
		case p.out <- event:
		default:
			p.overflow.Store(true)
			p.stop()
		}
	}
}

func (h *Handler) Shutdown(ctx context.Context) {
	s := &h.events
	s.mu.Lock()

	s.closed = true
	for _, group := range s.peers {
		for p := range group {
			p.stop()
		}
	}
	s.mu.Unlock()

	done := make(chan struct{})

	go func() { s.active.Wait(); close(done) }()

	select {
	case <-done:
	case <-ctx.Done():
	}
}
