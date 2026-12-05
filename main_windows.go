package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")
var dialog = syscall.NewLazyDLL("comdlg32.dll")
var create = user.NewProc("CreateWindowExW")
var send = user.NewProc("SendMessageW")
var setText = user.NewProc("SetWindowTextW")
var getText = user.NewProc("GetWindowTextW")
var message = user.NewProc("MessageBoxW")
var enable = user.NewProc("EnableWindow")
var post = user.NewProc("PostMessageW")
var fields [3]uintptr
var buttons [4]uintptr
var logBox, window uintptr
var busy bool
var results = make(chan string, 1)
var logs = make(chan string, 1024)

func ptr(s string) uintptr { p, _ := syscall.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }
func text(h uintptr) string {
	b := make([]uint16, 32768)
	getText.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b)
}
func set(h uintptr, s string) { setText.Call(h, ptr(s)) }
func appendLog(s string) {
	send.Call(logBox, 0xB1, ^uintptr(0), ^uintptr(0))
	send.Call(logBox, 0xC2, 0, ptr(time.Now().Format("15:04:05")+"  "+s+"\r\n"))
}
func msg(s string, flags uintptr) uintptr {
	v, _, _ := message.Call(window, ptr(s), ptr("RED-TS Updater"), flags)
	return v
}

type ofn struct {
	Size                               uint32
	Owner, Instance                    uintptr
	Filter, CustomFilter               uintptr
	MaxCustom, FilterIndex             uint32
	File                               uintptr
	MaxFile                            uint32
	FileTitle                          uintptr
	MaxFileTitle                       uint32
	InitialDir, Title                  uintptr
	Flags                              uint32
	FileOffset, FileExtension          uint16
	DefExt                             uintptr
	CustData, Hook, Template, Reserved uintptr
	Reserved2, FlagsEx                 uint32
}

func pick(i int) string {
	b := make([]uint16, 32768)
	copy(b, syscall.StringToUTF16(text(fields[i])))
	filter := "Excel (*.xlsx)\x00*.xlsx\x00\x00"
	if i == 1 {
		filter = "ZIP (*.zip)\x00*.zip\x00\x00"
	}
	ff := []uint16{}
	for _, r := range filter {
		ff = append(ff, uint16(r))
	}
	o := ofn{Owner: window, Filter: uintptr(unsafe.Pointer(&ff[0])), File: uintptr(unsafe.Pointer(&b[0])), MaxFile: uint32(len(b)), Flags: 0x80000 | 0x800 | 0x1000, DefExt: ptr("xlsx")}
	o.Size = uint32(unsafe.Sizeof(o))
	p := dialog.NewProc("GetOpenFileNameW")
	if i == 2 {
		p = dialog.NewProc("GetSaveFileNameW")
		o.Flags = 0x80000 | 0x800 | 2
	}
	v, _, _ := p.Call(uintptr(unsafe.Pointer(&o)))
	runtime.KeepAlive(ff)
	runtime.KeepAlive(b)
	if v == 0 {
		return ""
	}
	return syscall.UTF16ToString(b)
}
func control(class, label string, style uint32, x, y, w, h, id int) uintptr {
	v, _, _ := create.Call(0, ptr(class), ptr(label), uintptr(style|0x50000000), uintptr(x), uintptr(y), uintptr(w), uintptr(h), window, uintptr(id), 0, 0)
	font, _, _ := syscall.NewLazyDLL("gdi32.dll").NewProc("GetStockObject").Call(17)
	send.Call(v, 0x30, font, 1)
	return v
}
func wnd(h, m, w, l uintptr) uintptr {
	switch m {
	case 0x111:
		id := int(w & 0xffff)
		if busy {
			return 0
		}
		if id >= 101 && id <= 103 {
			i := id - 101
			if p := pick(i); p != "" {
				set(fields[i], p)
				if i == 0 && text(fields[2]) == "" {
					set(fields[2], filepath.Join(filepath.Dir(p), "Horarios RED-TS actualizado "+time.Now().Format("2006-01-02")+".xlsx"))
				}
			}
			return 0
		}
		if id == 104 {
			a, b, c := text(fields[0]), text(fields[1]), text(fields[2])
			if a == "" || b == "" || c == "" {
				msg("Seleccione los tres archivos.", 0x30)
				return 0
			}
			if _, e := os.Stat(c); e == nil && msg("¿Reemplazar el archivo de salida?", 0x24) != 6 {
				return 0
			}
			busy = true
			for _, v := range buttons {
				enable.Call(v, 0)
			}
			set(logBox, "")
			go func() {
				e := process(a, b, c, func(s string) { logs <- s; post.Call(h, 0x8001, 0, 0) })
				s := "Actualización completada: " + c
				if e != nil {
					s = "ERROR: " + e.Error()
				}
				results <- s
				post.Call(h, 0x8002, 0, 0)
			}()
			return 0
		}
	case 0x8001:
		for {
			select {
			case s := <-logs:
				appendLog(s)
			default:
				return 0
			}
		}
	case 0x8002:
		s := <-results
		appendLog(s)
		busy = false
		for _, v := range buttons {
			enable.Call(v, 1)
		}
		flags := uintptr(0x40)
		if strings.HasPrefix(s, "ERROR") {
			flags = 0x10
		}
		msg(s, flags)
		return 0
	case 0x10:
		if busy {
			msg("Espere a que termine el proceso.", 0x30)
			return 0
		}
	case 2:
		user.NewProc("PostQuitMessage").Call(0)
		return 0
	}
	v, _, _ := user.NewProc("DefWindowProcW").Call(h, m, w, l)
	return v
}

type wc struct {
	Style                                           uint32
	Proc                                            uintptr
	ClsExtra, WndExtra                              int32
	Instance, Icon, Cursor, Background, Menu, Class uintptr
}
type winmsg struct {
	H       uintptr
	M       uint32
	W, L    uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

func main() {
	runtime.LockOSThread()
	inst, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	cursor, _, _ := user.NewProc("LoadCursorW").Call(0, 32512)
	cls := ptr("REDTSUpdaterV2")
	c := wc{Proc: syscall.NewCallback(wnd), Instance: inst, Cursor: cursor, Background: 6, Class: cls}
	v, _, e := user.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&c)))
	if v == 0 {
		fmt.Println(e)
		return
	}
	window, _, _ = create.Call(0, cls, ptr("RED-TS Updater | v2.0.0"), 0x00CA0000, 100, 100, 850, 650, 0, 0, inst, 0)
	if window == 0 {
		return
	}
	control("STATIC", "RED-TS UPDATER — Actualización de horarios de operación", 0, 20, 20, 790, 30, 0)
	for i, label := range []string{"1. Excel base vigente", "2. ZIP con Anexos N°1", "3. Archivo Excel de salida"} {
		y := 65 + i*75
		control("STATIC", label, 0, 20, y, 790, 20, 0)
		fields[i] = control("EDIT", "", 0x800000|0x80, 20, y+24, 650, 28, 0)
		buttons[i] = control("BUTTON", "Examinar...", 0, 680, y+24, 130, 28, 101+i)
	}
	buttons[3] = control("BUTTON", "PROCESAR ACTUALIZACIÓN", 0, 20, 295, 790, 45, 104)
	control("STATIC", "RESULTADO Y REGISTRO DEL PROCESO", 0, 20, 355, 790, 22, 0)
	logBox = control("EDIT", "", 0x800000|0x200000|0x804|0x40, 20, 380, 790, 210, 0)
	user.NewProc("ShowWindow").Call(window, 5)
	var m winmsg
	for {
		r, _, _ := user.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		user.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
		user.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
	}
}
