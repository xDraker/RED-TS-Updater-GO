package main

import (
	"syscall"
	"unsafe"
)

var feedbackStatus, feedbackProgress uintptr
var currentFeedback feedbackPhase

func createProgressControl() uintptr {
	// A native marquee indicates activity, not a fictitious completion
	// percentage. Text remains authoritative if the control is unavailable.
	common := syscall.NewLazyDLL("comctl32.dll").NewProc("InitCommonControlsEx")
	if common.Find() != nil {
		return 0
	}
	params := struct{ Size, Classes uint32 }{8, 0x20} // ICC_PROGRESS_CLASS
	if ok, _, _ := common.Call(uintptr(unsafe.Pointer(&params))); ok == 0 {
		return 0
	}
	h, _, _ := create.Call(0, ptr("msctls_progress32"), ptr(""), 0x40000008, 0, 0, 100, 10, window, 502, 0, 0) // WS_CHILD | PBS_MARQUEE
	return h
}
func setOperationFeedback(phase feedbackPhase) {
	wasActive := currentFeedback.active()
	currentFeedback = phase
	if feedbackStatus != 0 {
		set(feedbackStatus, phase.label())
	}
	if feedbackProgress != 0 && wasActive != phase.active() {
		if phase.active() {
			user.NewProc("ShowWindow").Call(feedbackProgress, 5)
			send.Call(feedbackProgress, 0x40A, 1, 40) // PBM_SETMARQUEE
		} else {
			send.Call(feedbackProgress, 0x40A, 0, 0)
			user.NewProc("ShowWindow").Call(feedbackProgress, 0)
		}
	}
}
func requestOperationStop() {
	if !busy || !currentFeedback.canStop() {
		return
	}
	stopRequested.Store(true)
	enable.Call(stopButton, 0)
	setOperationFeedback(feedbackStopping)
	appendLog("Cancelación solicitada; esperando punto seguro...")
	// Keep the status readable and focus the log rather than a disabled
	// control; Escape during cancellation never sends a second request.
	focusControl(logBox, false)
}
