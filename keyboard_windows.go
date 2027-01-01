package main

import (
	"strconv"
	"syscall"
	"unsafe"
)

var pickerOrigin uintptr

func getFocus() uintptr {
	h, _, _ := user.NewProc("GetFocus").Call()
	return h
}

func canFocus(h uintptr) bool {
	if h == 0 {
		return false
	}
	visible, _, _ := user.NewProc("IsWindowVisible").Call(h)
	enabled, _, _ := user.NewProc("IsWindowEnabled").Call(h)
	return visible != 0 && enabled != 0
}

func controlClass(h uintptr) string {
	var buf [64]uint16
	user.NewProc("GetClassNameW").Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:])
}

func pickerLayoutHandles() map[string]uintptr {
	handles := map[string]uintptr{"title": pickerTitle, "all": pickerAll, "none": pickerNone, "accept": pickerAccept, "cancel": pickerCancel}
	for i, h := range pickerChecks {
		handles["choice"+strconv.Itoa(i)] = h
	}
	return handles
}

func focusContext(picker bool) (uintptr, *layoutWindowState, map[string]uintptr, func()) {
	if picker {
		return pickerWindow, &pickerLayoutState, pickerLayoutHandles(), relayoutPicker
	}
	return window, &mainLayoutState, mainLayoutHandles(), relayoutMain
}

func focusTargets(picker bool) []uintptr {
	_, state, handles, _ := focusContext(picker)
	var result []uintptr
	for _, id := range layoutFocusOrder(state.plan) {
		if h := handles[id]; canFocus(h) {
			result = append(result, h)
		}
	}
	return result
}

func focusControl(h uintptr, picker bool) {
	if !canFocus(h) {
		return
	}
	_, state, handles, relayout := focusContext(picker)
	for id, child := range handles {
		if child != h {
			continue
		}
		if rect, ok := state.plan.Rects[id]; ok {
			top, bottom := layoutScale(rect.Y, state.dpi), layoutScale(rect.Y+rect.H, state.dpi)
			offset := state.offset
			if top < offset || bottom-top > state.page {
				offset = top
			} else if bottom > offset+state.page {
				offset = bottom - state.page
			}
			offset = maxLayout(0, minLayout(offset, state.maxOffset))
			if offset != state.offset {
				state.offset = offset
				relayout()
			}
		}
		break
	}
	user.NewProc("SetFocus").Call(h)
}

func moveKeyboardFocus(picker, backward bool) {
	targets := focusTargets(picker)
	current := -1
	for i, h := range targets {
		if h == getFocus() {
			current = i
			break
		}
	}
	if next := nextFocusIndex(len(targets), current, backward); next >= 0 {
		focusControl(targets[next], picker)
	}
}

func childOf(parent, child uintptr) bool {
	if parent == 0 || child == 0 {
		return false
	}
	if child == parent {
		return true
	}
	isChild, _, _ := user.NewProc("IsChild").Call(parent, child)
	return isChild != 0
}

// Native modal dialogs have their own message loop. Handle these keys only
// for the application window and its PO selector, never for system dialogs.
// Space remains the native button/checkbox interaction; Return cannot submit
// while the focus is in a path field or the read-only log.
func handleKeyboard(m winmsg) bool {
	if m.M != 0x100 { // WM_KEYDOWN
		return false
	}
	picker := pickerWindow != 0 && childOf(pickerWindow, m.H)
	if !picker && (pickerWindow != 0 || !childOf(window, m.H)) {
		return false
	}
	// The custom pre-translation consumes Tab before standard dialog handling.
	// Explicitly show native keyboard focus cues rather than relying on mouse state.
	if m.W == 9 || m.W == 13 || m.W == 27 {
		parent, _, _, _ := focusContext(picker)
		send.Call(parent, 0x127, 0x00010002, 0) // WM_CHANGEUISTATE, UIS_CLEAR | UISF_HIDEFOCUS
	}
	switch m.W {
	case 9: // Tab (also with Shift)
		state, _, _ := user.NewProc("GetKeyState").Call(0x10)
		moveKeyboardFocus(picker, int16(state) < 0)
		return true
	case 13: // Enter
		h := getFocus()
		if m.L&(1<<30) == 0 && canFocus(h) && controlClass(h) == "Button" {
			send.Call(h, 0xF5, 0, 0) // BM_CLICK
		}
		return true
	case 27: // Escape
		if m.L&(1<<30) != 0 {
			return true
		}
		if picker {
			post.Call(pickerWindow, 0x10, 0, 0) // WM_CLOSE; selection remains unchanged
		} else if busy {
			if canFocus(stopButton) {
				focusControl(stopButton, false) // require deliberate activation
			} else {
				focusControl(logBox, false)
			}
		} else {
			focusControl(tabs[mode], false)
		}
		return true
	}
	return false
}
