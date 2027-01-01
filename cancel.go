package main

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
)

// One sequential GUI operation owns a generation of the stop signal. The
// synchronous checks remain cheap, and blocked network I/O is interrupted by
// context cancellation instead of a ticker. Reset invalidates old contexts;
// an earlier cancellation can never carry over into the next operation.
type operationStop struct {
	requested atomic.Bool
	mu        sync.Mutex
	ctx       context.Context
	cancel    context.CancelFunc
}

var stopRequested operationStop

func (s *operationStop) Store(stop bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requested.Store(stop)
	if s.cancel != nil {
		s.cancel()
	}
	if !stop {
		s.ctx, s.cancel = nil, nil
	}
}
func (s *operationStop) Load() bool { return s.requested.Load() }
func (s *operationStop) Context() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx == nil {
		s.ctx, s.cancel = context.WithCancel(context.Background())
		if s.requested.Load() {
			s.cancel()
		}
	}
	return s.ctx
}

func checkStop() error {
	if stopRequested.Load() {
		return context.Canceled
	}
	return nil
}

// Chunked local reads check both sides of each read; a cancellation while
// a read is in progress is returned before those bytes can be used.
type stoppableReader struct{ r io.Reader }

func (r stoppableReader) Read(p []byte) (int, error) {
	if e := checkStop(); e != nil {
		return 0, e
	}
	if len(p) > 256<<10 {
		p = p[:256<<10]
	}
	n, e := r.r.Read(p)
	if stop := checkStop(); stop != nil {
		return n, stop
	}
	return n, e
}
