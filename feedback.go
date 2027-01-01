package main

import (
	"context"
	"errors"
)

type feedbackPhase uint8

const (
	feedbackIdle feedbackPhase = iota
	feedbackQuery
	feedbackQueryReady
	feedbackProcessing
	feedbackStopping
	feedbackSuccess
	feedbackCanceled
	feedbackError
)

func (p feedbackPhase) label() string {
	switch p {
	case feedbackQuery:
		return "Consultando anexos DTPM…"
	case feedbackQueryReady:
		return "Anexos disponibles para seleccionar"
	case feedbackProcessing:
		return "Procesando archivos…"
	case feedbackStopping:
		return "Detención solicitada · esperando punto seguro"
	case feedbackSuccess:
		return "Proceso completado"
	case feedbackCanceled:
		return "Proceso cancelado"
	case feedbackError:
		return "Proceso detenido por error · revisar registro"
	default:
		return "Listo para procesar"
	}
}
func (p feedbackPhase) active() bool {
	return p == feedbackQuery || p == feedbackProcessing || p == feedbackStopping
}
func (p feedbackPhase) canStop() bool {
	return p == feedbackQuery || p == feedbackProcessing
}
func finalFeedback(err error) feedbackPhase {
	if err == nil {
		return feedbackSuccess
	}
	if errors.Is(err, context.Canceled) {
		return feedbackCanceled
	}
	return feedbackError
}
