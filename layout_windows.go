package main

import (
	"runtime"
	"strconv"
	"syscall"
	"unsafe"
)

type winRect struct{ Left, Top, Right, Bottom int32 }
type monitorInfo struct {
	Size          uint32
	Monitor, Work winRect
	Flags         uint32
}
type minMaxInfo struct{ Reserved, MaxSize, MaxPosition, MinTrackSize, MaxTrackSize struct{ X, Y int32 } }
type winScrollInfo struct {
	Size, Mask    uint32
	Min, Max      int32
	Page          uint32
	Pos, TrackPos int32
}
type layoutWindowState struct {
	dpi, offset, maxOffset, page, fontDPI int
	font                                  uintptr
	layingOut                             bool
}

var mainLayoutState, pickerLayoutState layoutWindowState
var layoutCopyMemory = syscall.NewLazyDLL("ntdll.dll").NewProc("RtlMoveMemory")
var logLabel uintptr
var pickerAll, pickerNone, pickerTitle, pickerAccept, pickerCancel uintptr

func enableLayoutDPI() {
	p := user.NewProc("SetProcessDpiAwarenessContext")
	if p.Find() == nil {
		if ok, _, _ := p.Call(^uintptr(3)); ok != 0 {
			return
		}
	}
	p = user.NewProc("SetProcessDPIAware")
	if p.Find() == nil {
		p.Call()
	}
}
func windowDPI(h uintptr) int {
	if h != 0 {
		p := user.NewProc("GetDpiForWindow")
		if p.Find() == nil {
			if n, _, _ := p.Call(h); n >= 96 && n <= 768 {
				return int(n)
			}
		}
	}
	p := user.NewProc("GetDpiForSystem")
	if p.Find() == nil {
		if n, _, _ := p.Call(); n >= 96 && n <= 768 {
			return int(n)
		}
	}
	return 96
}
func monitorWork(h uintptr, suggested *winRect) winRect {
	var monitor uintptr
	if suggested != nil {
		monitor, _, _ = user.NewProc("MonitorFromRect").Call(uintptr(unsafe.Pointer(suggested)), 2)
	} else if h != 0 {
		monitor, _, _ = user.NewProc("MonitorFromWindow").Call(h, 2)
	}
	if monitor != 0 {
		mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
		if ok, _, _ := user.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&mi))); ok != 0 && mi.Work.Right > mi.Work.Left && mi.Work.Bottom > mi.Work.Top {
			return mi.Work
		}
	}
	var r winRect
	if ok, _, _ := user.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&r)), 0); ok != 0 && r.Right > r.Left && r.Bottom > r.Top {
		return r
	}
	w, _, _ := user.NewProc("GetSystemMetrics").Call(0)
	ht, _, _ := user.NewProc("GetSystemMetrics").Call(1)
	return winRect{0, 0, int32(w), int32(ht)}
}
func fitLayoutWindow(work winRect, w, h int, preferred *winRect) winRect {
	availableW := maxLayout(1, int(work.Right-work.Left))
	availableH := maxLayout(1, int(work.Bottom-work.Top))
	w = minLayout(availableW, maxLayout(1, w))
	h = minLayout(availableH, maxLayout(1, h))
	x, y := int(work.Left)+(availableW-w)/2, int(work.Top)+(availableH-h)/2
	if preferred != nil {
		x = maxLayout(int(work.Left), minLayout(int(preferred.Left), int(work.Right)-w))
		y = maxLayout(int(work.Top), minLayout(int(preferred.Top), int(work.Bottom)-h))
	}
	return winRect{int32(x), int32(y), int32(x + w), int32(y + h)}
}
func initialLayoutWindow(owner uintptr, w, h, dpi int) winRect {
	return fitLayoutWindow(monitorWork(owner, nil), layoutScale(w, dpi), layoutScale(h, dpi), nil)
}
func applyLayoutDPI(h, w, l uintptr, state *layoutWindowState, layout func()) {
	dpi := int(w & 0xffff)
	if dpi == 0 {
		dpi = windowDPI(h)
	}
	if state.dpi > 0 {
		state.offset = layoutScale(layoutUnscale(state.offset, state.dpi), dpi)
	}
	state.dpi = dpi
	if l != 0 {
		var suggested winRect
		// Windows guarantees this pointer for WM_DPICHANGED. Copy directly via the
		// native memory API rather than retaining an integer as a Go pointer.
		layoutCopyMemory.Call(uintptr(unsafe.Pointer(&suggested)), l, unsafe.Sizeof(suggested))
		runtime.KeepAlive(&suggested)
		fitted := fitLayoutWindow(monitorWork(h, &suggested), int(suggested.Right-suggested.Left), int(suggested.Bottom-suggested.Top), &suggested)
		// SWP_NOZORDER | SWP_NOACTIVATE
		user.NewProc("SetWindowPos").Call(h, 0, uintptr(fitted.Left), uintptr(fitted.Top), uintptr(fitted.Right-fitted.Left), uintptr(fitted.Bottom-fitted.Top), 0x14)
	}
	layout()
}
func setLayoutMinTrack(h, l uintptr, state *layoutWindowState, w, ht int) {
	if l == 0 {
		return
	}
	dpi := state.dpi
	if dpi == 0 {
		dpi = windowDPI(h)
	}
	work := monitorWork(h, nil)
	var info minMaxInfo
	layoutCopyMemory.Call(uintptr(unsafe.Pointer(&info)), l, unsafe.Sizeof(info))
	info.MinTrackSize.X = int32(minLayout(int(work.Right-work.Left), layoutScale(w, dpi)))
	info.MinTrackSize.Y = int32(minLayout(int(work.Bottom-work.Top), layoutScale(ht, dpi)))
	layoutCopyMemory.Call(l, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	runtime.KeepAlive(&info)
}
func destroyLayoutFont(state *layoutWindowState) {
	if state.font != 0 {
		syscall.NewLazyDLL("gdi32.dll").NewProc("DeleteObject").Call(state.font)
		state.font = 0
	}
	*state = layoutWindowState{}
}
func updateLayoutFont(state *layoutWindowState, handles map[string]uintptr) {
	// Always use the same logical 10 pt UI font, scaled for the active monitor.
	if state.font != 0 {
		return
	}
	gdi := syscall.NewLazyDLL("gdi32.dll")
	font, _, _ := gdi.NewProc("CreateFontW").Call(uintptr(-layoutScale(13, state.dpi)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0, ptr("Segoe UI"))
	if font == 0 {
		return
	}
	state.font = font
	state.fontDPI = state.dpi
	for _, h := range handles {
		if h != 0 {
			send.Call(h, 0x30, font, 1)
		}
	}
}
func refreshLayoutFont(state *layoutWindowState, handles map[string]uintptr) {
	if state.font != 0 && state.fontDPI == state.dpi {
		return
	}
	old := state.font
	state.font = 0
	updateLayoutFont(state, handles)
	if old != 0 {
		if state.font == 0 {
			state.font = old
		} else {
			syscall.NewLazyDLL("gdi32.dll").NewProc("DeleteObject").Call(old)
		}
	}
}
func placeLayoutWindow(h uintptr, state *layoutWindowState, plan layoutPlan, handles map[string]uintptr, clientHeight int) {
	content := layoutScale(plan.Height, state.dpi)
	state.maxOffset = maxLayout(0, content-clientHeight)
	state.page = maxLayout(1, clientHeight)
	state.offset = maxLayout(0, minLayout(state.offset, state.maxOffset))
	// SIF_RANGE | SIF_PAGE | SIF_POS | SIF_DISABLENOSCROLL
	si := winScrollInfo{Size: uint32(unsafe.Sizeof(winScrollInfo{})), Mask: 0x0F, Min: 0, Max: int32(maxLayout(0, content-1)), Page: uint32(state.page), Pos: int32(state.offset)}
	user.NewProc("SetScrollInfo").Call(h, 1, uintptr(unsafe.Pointer(&si)), 1)
	for id, rect := range plan.Rects {
		child := handles[id]
		if child == 0 {
			continue
		}
		x, y := layoutScale(rect.X, state.dpi), layoutScale(rect.Y, state.dpi)
		w := layoutScale(rect.X+rect.W, state.dpi) - x
		ht := layoutScale(rect.Y+rect.H, state.dpi) - y
		user.NewProc("MoveWindow").Call(child, uintptr(x), uintptr(y-state.offset), uintptr(w), uintptr(ht), 1)
	}
}
func scrollLayoutWindow(h, w uintptr, state *layoutWindowState, wheel bool, layout func()) bool {
	if state.maxOffset <= 0 {
		return false
	}
	pos := state.offset
	if wheel {
		pos -= int(int16(w>>16)) * layoutScale(48, state.dpi) / 120
	} else {
		switch w & 0xffff {
		case 0:
			pos -= layoutScale(24, state.dpi)
		case 1:
			pos += layoutScale(24, state.dpi)
		case 2:
			pos -= state.page
		case 3:
			pos += state.page
		case 4, 5:
			si := winScrollInfo{Size: uint32(unsafe.Sizeof(winScrollInfo{})), Mask: 0x10}
			if ok, _, _ := user.NewProc("GetScrollInfo").Call(h, 1, uintptr(unsafe.Pointer(&si))); ok != 0 {
				pos = int(si.TrackPos)
			} else {
				pos = int((w >> 16) & 0xffff)
			}
		case 6:
			pos = 0
		case 7:
			pos = state.maxOffset
		default:
			return true
		}
	}
	if pos != state.offset {
		state.offset = maxLayout(0, minLayout(pos, state.maxOffset))
		layout()
	}
	return true
}
func mainLayoutHandles() map[string]uintptr {
	handles := map[string]uintptr{"rosterLabel": poRosterLabel, "roster": poRosterEdit, "zip": zipButton, "auto8": auto8Check, "include8": include8Check, "select": poSelectButton, "refresh": poRefreshButton, "process": buttons[3], "stop": stopButton, "logLabel": logLabel, "log": logBox, "poAll": poAllButton, "poList": poList}
	for i, h := range tabs {
		handles["tab"+strconv.Itoa(i)] = h
	}
	for i, h := range fields {
		n := strconv.Itoa(i)
		handles["field"+n] = h
		handles["browse"+n] = buttons[i]
		handles["label"+n] = labels[i]
	}
	for i, h := range outputButtons {
		handles["out"+strconv.Itoa(i)] = h
	}
	for i, h := range poChecks {
		handles["po"+strconv.Itoa(i)] = h
	}
	return handles
}
func relayoutMain() {
	state := &mainLayoutState
	if window == 0 || logBox == 0 || state.layingOut {
		return
	}
	state.layingOut = true
	defer func() { state.layingOut = false }()
	var r winRect
	user.NewProc("GetClientRect").Call(window, uintptr(unsafe.Pointer(&r)))
	if r.Right <= 0 || r.Bottom <= 0 {
		return
	}
	state.dpi = windowDPI(window)
	handles := mainLayoutHandles()
	refreshLayoutFont(state, handles)
	plan := mainFormLayout(layoutUnscale(int(r.Right), state.dpi), layoutUnscale(int(r.Bottom), state.dpi), formLayoutState{Mode: mode, Reference: mode == 0 || !automaticReference(), Zip: mode == 3 || mode != 0 && outputMode != 0, Selector: mode == 1 || selectorActive(), POList: poListOpen})
	placeLayoutWindow(window, state, plan, handles, int(r.Bottom))
}
func relayoutPicker() {
	state := &pickerLayoutState
	if pickerWindow == 0 || pickerAccept == 0 || state.layingOut {
		return
	}
	state.layingOut = true
	defer func() { state.layingOut = false }()
	var r winRect
	user.NewProc("GetClientRect").Call(pickerWindow, uintptr(unsafe.Pointer(&r)))
	if r.Right <= 0 || r.Bottom <= 0 {
		return
	}
	state.dpi = windowDPI(pickerWindow)
	handles := map[string]uintptr{"title": pickerTitle, "all": pickerAll, "none": pickerNone, "accept": pickerAccept, "cancel": pickerCancel}
	for i, h := range pickerChecks {
		handles["choice"+strconv.Itoa(i)] = h
	}
	refreshLayoutFont(state, handles)
	plan := poPickerLayout(layoutUnscale(int(r.Right), state.dpi), layoutUnscale(int(r.Bottom), state.dpi), len(pickerChecks))
	placeLayoutWindow(pickerWindow, state, plan, handles, int(r.Bottom))
}
