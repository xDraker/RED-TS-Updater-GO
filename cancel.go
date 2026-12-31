package main

import (
	"context"
	"sync/atomic"
)

var stopRequested atomic.Bool

func checkStop() error {
	if stopRequested.Load() {
		return context.Canceled
	}
	return nil
}
