package main

import (
	"syscall"
	"unsafe"
)

// Rectangles are in 96-DPI logical units. Scroll positions are physical pixels.
type controlBounds struct {
	h               uintptr
	x, y, w, height int
}
type formLayout struct {
	width, height, dpi int
	offset             [2]int
	view               [2]int
	items              []controlBounds
	font               uintptr
	moving             bool
}

var forms = map[uintptr]*formLayout{}
var gdi = syscall.NewLazyDLL("gdi32.dll")

func focus(h uintptr) { user.NewProc("SetFocus").Call(h) }
func initDPI() {
	p := user.NewProc("SetProcessDpiAwarenessContext")
	if p.Find() == nil {
		p.Call(^uintptr(3))
		if thread := user.NewProc("SetThreadDpiAwarenessContext"); thread.Find() == nil {
			thread.Call(^uintptr(3))
		}
	} else {
		user.NewProc("SetProcessDPIAware").Call()
	}
}
func (f *formLayout) px(v int) int { return (v*f.dpi + 48) / 96 }
func startForm(h uintptr, w, height int) {
	dpi := uintptr(96)
	if p := user.NewProc("GetDpiForWindow"); p.Find() == nil {
		dpi, _, _ = p.Call(h)
	}
	f := &formLayout{width: w, height: height, dpi: int(dpi)}
	forms[h] = f
	var work [4]int32
	user.NewProc("SystemParametersInfoW").Call(48, 0, uintptr(unsafe.Pointer(&work)), 0)
	if work[2] > work[0] && work[3] > work[1] {
		aw, ah := int(work[2]-work[0]), int(work[3]-work[1])
		ww, wh := min(aw, f.px(w+24)), min(ah, f.px(height+48))
		user.NewProc("SetWindowPos").Call(h, 0, uintptr(int(work[0])+(aw-ww)/2), uintptr(int(work[1])+(ah-wh)/2), uintptr(ww), uintptr(wh), 0x14)
	}
	f.refreshFont()
}
func (f *formLayout) refreshFont() {
	old := f.font
	name, _ := syscall.UTF16PtrFromString("Segoe UI")
	f.font, _, _ = gdi.NewProc("CreateFontW").Call(uintptr(-f.px(13)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(name)))
	for _, v := range f.items {
		send.Call(v.h, 0x30, f.font, 1)
	}
	if old != 0 {
		gdi.NewProc("DeleteObject").Call(old)
	}
}
func trackControl(parent, h uintptr, x, y, w, height int) {
	f := forms[parent]
	f.items = append(f.items, controlBounds{h, x, y, w, height})
	send.Call(h, 0x30, f.font, 1)
}
func (f *formLayout) layout(h uintptr) {
	if f.moving {
		return
	}
	f.moving = true
	defer func() { f.moving = false }()
	for pass := 0; pass < 3; pass++ {
		var rect [4]int32
		user.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&rect)))
		for axis, extent := range []int{f.px(f.width), f.px(f.height)} {
			page := int(rect[axis+2])
			f.view[axis] = page
			f.offset[axis] = min(max(0, f.offset[axis]), max(0, extent-page))
			info := [7]int32{28, 7, 0, int32(extent - 1), int32(page), int32(f.offset[axis]), 0}
			user.NewProc("SetScrollInfo").Call(h, uintptr(axis), uintptr(unsafe.Pointer(&info)), 1)
		}
	}
	for _, v := range f.items {
		w, height := f.px(v.w), f.px(v.height)
		if v.h == logBox {
			w += max(0, f.view[0]-f.px(f.width))
			height += max(0, f.view[1]-f.px(f.height))
		}
		user.NewProc("MoveWindow").Call(v.h, uintptr(f.px(v.x)-f.offset[0]), uintptr(f.px(v.y)-f.offset[1]), uintptr(w), uintptr(height), 1)
	}
}
func layoutMessage(h, m, w, l uintptr) bool {
	f := forms[h]
	if f == nil {
		return false
	}
	switch m {
	case 2:
		delete(forms, h)
		if f.font != 0 {
			gdi.NewProc("DeleteObject").Call(f.font)
		}
		return false
	case 5:
		if w == 1 {
			return false
		}
	case 0x2e0:
		f.dpi = int(w & 0xffff)
		f.refreshFont()
		var r [4]int32
		kernel.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&r)), l, unsafe.Sizeof(r))
		user.NewProc("SetWindowPos").Call(h, 0, uintptr(r[0]), uintptr(r[1]), uintptr(r[2]-r[0]), uintptr(r[3]-r[1]), 0x14)
	case 0x20a:
		f.offset[1] -= int(int16(w>>16)) * f.px(48) / 120
	case 0x114, 0x115:
		if l != 0 {
			return false
		}
		a := int(m - 0x114)
		switch w & 0xffff {
		case 0:
			f.offset[a] -= f.px(24)
		case 1:
			f.offset[a] += f.px(24)
		case 2:
			f.offset[a] -= f.view[a]
		case 3:
			f.offset[a] += f.view[a]
		case 4, 5:
			f.offset[a] = int(w >> 16)
		case 6:
			f.offset[a] = 0
		case 7:
			f.offset[a] = f.px(max(f.height, f.width))
		}
	default:
		return false
	}
	f.layout(h)
	return true
}
func dialogKey(m *winmsg) bool {
	if m.M != 0x100 && m.M != 0x104 && m.M != 0x106 {
		return false
	}
	parent := window
	if pickerWindow != 0 {
		parent = pickerWindow
	}
	if m.W == 27 && pickerWindow == 0 && busy {
		send.Call(stopButton, 0xf5, 0, 0)
		return true
	}
	if m.W == 27 && pickerWindow != 0 {
		send.Call(parent, 0x10, 0, 0)
		return true
	}
	if m.W == 13 && pickerWindow != 0 {
		h, _, _ := user.NewProc("GetFocus").Call()
		send.Call(h, 0xf5, 0, 0)
		return true
	}
	if m.W == 13 && parent == window {
		h, _, _ := user.NewProc("GetFocus").Call()
		for _, v := range forms[parent].items {
			if h == v.h {
				kind, _, _ := send.Call(h, 0x87, 0, 0)
				if kind&0x2000 != 0 {
					send.Call(h, 0xf5, 0, 0)
				}
				return true
			}
		}
	}
	ok, _, _ := user.NewProc("IsDialogMessageW").Call(parent, uintptr(unsafe.Pointer(m)))
	if ok == 0 {
		return false
	}
	h, _, _ := user.NewProc("GetFocus").Call()
	if f := forms[parent]; f != nil {
		for _, v := range f.items {
			if v.h == h {
				for a, start := range []int{v.x, v.y} {
					end := start + []int{v.w, v.height}[a]
					f.offset[a] = min(f.px(start), max(f.offset[a], f.px(end)-f.view[a]))
				}
				f.layout(parent)
				break
			}
		}
	}
	return true
}
