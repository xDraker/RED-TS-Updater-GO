package main

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestFeedbackPhases(t *testing.T) {
	seen := map[string]bool{}
	for p := feedbackIdle; p <= feedbackError; p++ {
		if p.label() == "" || seen[p.label()] {
			t.Fatalf("estado ambiguo %d", p)
		}
		seen[p.label()] = true
		if p.active() != (p == feedbackQuery || p == feedbackProcessing || p == feedbackStopping) {
			t.Fatalf("actividad incorrecta: %v", p)
		}
		if p.canStop() != (p == feedbackQuery || p == feedbackProcessing) {
			t.Fatalf("detención incorrecta: %v", p)
		}
	}
	for _, tc := range []struct {
		err  error
		want feedbackPhase
	}{
		{nil, feedbackSuccess}, {context.Canceled, feedbackCanceled}, {fmt.Errorf("lectura: %w", context.Canceled), feedbackCanceled}, {errors.New("error"), feedbackError}, {context.DeadlineExceeded, feedbackError},
	} {
		if got := finalFeedback(tc.err); got != tc.want {
			t.Fatalf("%v: %v", tc.err, got)
		}
	}
}
