package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// appVersion is overridden for tagged Windows builds by the linker.
var appVersion = "v2.5.0 Dev"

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
var logBox, window, statusLine, progress uintptr
var busy bool
var stopButton uintptr
var outputMode = 1
var zipButton uintptr
var zipEnabled = true
var poProducts = [2]bool{true, true}
var poChecks [2]uintptr
var poRosterLabel, poRosterEdit uintptr
var auto8 bool
var auto8Check uintptr
var include8 bool
var include8Check uintptr
var poSelectButton, poList, poRefreshButton, poAllButton uintptr
var poSelections [4]map[string]bool
var poCacheDir, poCacheArchive string
var poChoices []poChoice
var poListOpen bool
var poQueryResults = make(chan poQueryResult, 1)

type poQueryResult struct {
	dir, archive string
	choices      []poChoice
	err          error
}

func selectorActive() bool {
	return mode == 1 && auto8 || mode == 2 && strings.TrimSpace(text(fields[0])) == ""
}
func closePOList() {
	poListOpen = false
	user.NewProc("ShowWindow").Call(poAllButton, 0)
	user.NewProc("ShowWindow").Call(poList, 0)
	user.NewProc("ShowWindow").Call(logBox, 5)
}
func resetPOSelector() {
	closePOList()
	poChoices = nil
	send.Call(poList, 0x184, 0, 0)
	set(poSelectButton, "Consultar anexos DTPM...")
}
func refreshPOSelector() {
	show := uintptr(0)
	if selectorActive() || mode == 1 {
		show = 5
	} else {
		closePOList()
	}
	user.NewProc("ShowWindow").Call(poSelectButton, show)
	user.NewProc("ShowWindow").Call(poRefreshButton, show)
}
func populatePOSelector() {
	resetPOSelector()
	for _, c := range cachedChoices {
		if eligiblePOChoice(c, mode, include8) {
			poChoices = append(poChoices, c)
			send.Call(poList, 0x180, 0, ptr(fmt.Sprintf("U%s | Anexo %d | %s", c.Unit, c.Annex, c.Name)))
		}
	}
	for i, c := range poChoices {
		if poSelections[mode] == nil || poSelections[mode][c.Name] {
			send.Call(poList, 0x185, 1, uintptr(i))
		}
	}
	updatePOCount()
}
func updatePOCount() {
	set(poSelectButton, fmt.Sprintf("Seleccionar anexos DTPM (%d/%d)", len(selectedPOChoices()), len(poChoices)))
}
func rememberPOSelection() {
	if len(poChoices) > 0 {
		poSelections[mode] = selectedPOChoices()
	}
}

var cachedChoices []poChoice
var pickerWindow uintptr
var pickerChecks []uintptr
var pickerProc = syscall.NewCallback(pickerWnd)

func pickerWnd(h, m, w, l uintptr) uintptr {
	if layoutMessage(h, m, w, l) {
		return 0
	}
	switch m {
	case 0x111:
		switch int(w & 0xffff) {
		case 1:
			count := 0
			for _, v := range pickerChecks {
				a, _, _ := send.Call(v, 0xF0, 0, 0)
				if a == 1 {
					count++
				}
			}
			if count == 0 {
				message.Call(h, ptr("Seleccione al menos un anexo."), ptr("DTPM"), 0x30)
				return 0
			}
			for i, v := range pickerChecks {
				a, _, _ := send.Call(v, 0xF0, 0, 0)
				send.Call(poList, 0x185, a, uintptr(i))
			}
			rememberPOSelection()
			updatePOCount()
			user.NewProc("DestroyWindow").Call(h)
			return 0
		case 2:
			user.NewProc("DestroyWindow").Call(h)
			return 0
		case 3, 4:
			state := uintptr(0)
			if w&0xffff == 3 {
				state = 1
			}
			for _, v := range pickerChecks {
				send.Call(v, 0xF1, state, 0)
			}
			return 0
		}
	case 0x10:
		user.NewProc("DestroyWindow").Call(h)
		return 0
	case 2:
		pickerWindow = 0
		pickerChecks = nil
		enable.Call(window, 1)
		user.NewProc("SetForegroundWindow").Call(window)
		focus(poSelectButton)
		return 0
	}
	v, _, _ := user.NewProc("DefWindowProcW").Call(h, m, w, l)
	return v
}
func showPOPicker() {
	if pickerWindow != 0 {
		return
	}
	if len(poChoices) == 0 {
		msg("No se encontraron anexos DTPM compatibles.", 0x30)
		return
	}
	inst, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	cursor, _, _ := user.NewProc("LoadCursorW").Call(0, 32512)
	cls := ptr("REDTSPickerV1")
	c := wc{Proc: pickerProc, Instance: inst, Cursor: cursor, Background: 6, Class: cls}
	user.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&c)))
	rows := (len(poChoices) + 1) / 2
	height := 155 + rows*32
	pickerWindow, _, _ = create.Call(0, cls, ptr("Seleccionar anexos DTPM"), 0x00FC0000, 140, 140, 680, uintptr(height), window, 0, inst, 0)
	if pickerWindow == 0 {
		msg("No se pudo abrir el selector DTPM.", 0x30)
		return
	}
	startForm(pickerWindow, 660, height-38)
	add := func(class, label string, style uintptr, x, y, w, h, id int) uintptr {
		v, _, _ := create.Call(0, ptr(class), ptr(label), style|0x50000000, uintptr(x), uintptr(y), uintptr(w), uintptr(h), pickerWindow, uintptr(id), inst, 0)
		trackControl(pickerWindow, v, x, y, w, h)
		return v
	}
	add("STATIC", "Marque las unidades y anexos que desea procesar.", 0, 18, 12, 630, 24, 0)
	add("BUTTON", "Seleccionar todos", 0x10000, 18, 42, 180, 26, 3)
	add("BUTTON", "Desmarcar todos", 0x10000, 210, 42, 180, 26, 4)
	selected := selectedPOChoices()
	pickerChecks = nil
	for i, c := range poChoices {
		v := add("BUTTON", fmt.Sprintf("U%s - Anexo %d", c.Unit, c.Annex), 0x10003, 18+(i%2)*320, 76+(i/2)*32, 300, 28, 100+i)
		if selected[c.Name] {
			send.Call(v, 0xF1, 1, 0)
		}
		pickerChecks = append(pickerChecks, v)
	}
	add("BUTTON", "Aceptar", 0x10001, 350, 80+rows*32, 140, 28, 1)
	add("BUTTON", "Cancelar", 0x10000, 500, 80+rows*32, 140, 28, 2)
	forms[pickerWindow].layout(pickerWindow)
	enable.Call(window, 0)
	user.NewProc("ShowWindow").Call(pickerWindow, 5)
	focus(pickerChecks[0])
}
func selectedPOChoices() map[string]bool {
	m := map[string]bool{}
	for i, c := range poChoices {
		v, _, _ := send.Call(poList, 0x187, uintptr(i), 0)
		if v == 1 {
			m[c.Name] = true
		}
	}
	return m
}
func selectorBusy(on bool) {
	busy = on
	if progress != 0 {
		if on {
			send.Call(progress, 0x40a, 1, 50)
			user.NewProc("ShowWindow").Call(progress, 5)
		} else {
			send.Call(progress, 0x40a, 0, 0)
			user.NewProc("ShowWindow").Call(progress, 0)
			set(statusLine, "Registro del proceso")
		}
	}
	v := uintptr(1)
	stop := uintptr(0)
	if on {
		v = 0
		stop = 1
	}
	for _, h := range []uintptr{poSelectButton, poRefreshButton, poAllButton, poList, auto8Check, include8Check, zipButton, poRosterEdit} {
		enable.Call(h, v)
	}
	for _, group := range [][]uintptr{buttons[:], tabs[:], fields[:], outputButtons[:], poChecks[:]} {
		for _, h := range group {
			enable.Call(h, v)
		}
	}
	enable.Call(stopButton, stop)
}
func wantsZip() bool { return zipEnabled && (mode == 3 || mode != 0 && outputMode != 0) }
func outputExt() string {
	if wantsZip() {
		return ".zip"
	}
	return ".xlsx"
}

var outputButtons [3]uintptr

func automaticReference() bool {
	return mode == 3 || mode == 1 && auto8 || mode == 2 && (include8 || strings.TrimSpace(text(fields[0])) == "")
}
func updateReference() {
	show := uintptr(5)
	if automaticReference() {
		show = 0
	}
	if mode != 0 {
		set(labels[1], "2. Referencia adicional de códigos TS/Usuario (opcional)")
	}
	for _, v := range []uintptr{labels[1], fields[1], buttons[1]} {
		user.NewProc("ShowWindow").Call(v, show)
	}
}
func folderOutput() bool { return !wantsZip() && (mode == 3 || mode != 0 && outputMode == 1) }
func previewOutput() {
	if fields[2] == 0 {
		return
	}
	v := strings.TrimSpace(text(fields[2]))
	base := strings.TrimSuffix(v, filepath.Ext(v))
	label := "3. Archivo de salida (" + outputExt() + ")"
	set(buttons[2], "&Destino…")
	if folderOutput() {
		set(buttons[2], "&Carpeta…")
		suffix := " - por unidad"
		if mode == 3 {
			suffix = " - PO"
		}
		label = "3. Carpeta nueva. Nombre base + " + suffix
		if v != "" {
			label = "3. Carpeta de salida: " + base + suffix
		}
	} else if !wantsZip() && mode != 0 && outputMode == 2 {
		label = "3. Excel y carpeta por unidad: " + base + " - por unidad"
	}
	set(labels[2], label)
}
func updateOutput() {
	updateReference()
	refreshPOSelector()
	showRoster := uintptr(0)
	if mode == 3 {
		showRoster = 5
	}
	for _, v := range []uintptr{poRosterLabel, poRosterEdit} {
		user.NewProc("ShowWindow").Call(v, showRoster)
	}
	for i, v := range outputButtons {
		show := uintptr(0)
		if mode != 0 {
			show = 5
		}
		user.NewProc("ShowWindow").Call(v, show)
		state := uintptr(0)
		if i == outputMode {
			state = 1
		}
		send.Call(v, 0xF1, state, 0)
	}
	show := uintptr(0)
	if mode == 3 || mode != 0 && outputMode != 0 {
		show = 5
	}
	user.NewProc("ShowWindow").Call(zipButton, show)
	state := uintptr(0)
	if zipEnabled {
		state = 1
	}
	send.Call(zipButton, 0xF1, state, 0)
	for i, v := range poChecks {
		show := uintptr(0)
		if mode == 3 {
			show = 5
		}
		user.NewProc("ShowWindow").Call(v, show)
		state := uintptr(0)
		if poProducts[i] {
			state = 1
		}
		send.Call(v, 0xF1, state, 0)
	}
	show8 := uintptr(0)
	checked8 := uintptr(0)
	if mode == 1 {
		show8 = 5
		if auto8 {
			checked8 = 1
			set(labels[0], "1. Anexo 8 adicional Excel o ZIP (opcional)")
			enable.Call(fields[0], 1)
			enable.Call(buttons[0], 1)
		} else {
			set(labels[0], "1. Anexo 8 Excel o ZIP")
			enable.Call(fields[0], 1)
			enable.Call(buttons[0], 1)
		}
	} else {
		enable.Call(fields[0], 1)
		enable.Call(buttons[0], 1)
	}
	user.NewProc("ShowWindow").Call(auto8Check, show8)
	send.Call(auto8Check, 0xF1, checked8, 0)
	showInclude := uintptr(0)
	stateInclude := uintptr(0)
	if mode == 2 {
		showInclude = 5
	}
	if include8 {
		stateInclude = 1
	}
	user.NewProc("ShowWindow").Call(include8Check, showInclude)
	send.Call(include8Check, 0xF1, stateInclude, 0)
	previewOutput()
	if v := text(fields[2]); v != "" {
		ext := filepath.Ext(v)
		if strings.EqualFold(ext, ".xlsx") || strings.EqualFold(ext, ".zip") {
			set(fields[2], strings.TrimSuffix(v, ext)+outputExt())
		}
	}
}
func pickFolder() string {
	var b [32768]uint16
	type browse struct {
		owner, root, display, title uintptr
		flags                       uint32
		callback, param             uintptr
		image                       int32
	}
	x := browse{owner: window, display: uintptr(unsafe.Pointer(&b[0])), title: ptr("Seleccione carpeta de salida"), flags: 0x41}
	shell := syscall.NewLazyDLL("shell32.dll")
	p, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&x)))
	if p == 0 {
		return ""
	}
	defer syscall.NewLazyDLL("ole32.dll").NewProc("CoTaskMemFree").Call(p)
	v, _, _ := shell.NewProc("SHGetPathFromIDListW").Call(p, uintptr(unsafe.Pointer(&b[0])))
	if v == 0 {
		return ""
	}
	return syscall.UTF16ToString(b[:])
}

var mode int
var labels [3]uintptr
var tabs [4]uintptr
var saved [4][3]string
var outputFolder string
var outputNames [4]string

func defaultOutputName(n int) string {
	return []string{"Horarios RED-TS actualizado ", "Anexos 8 consolidado ", "Anexo 8 convertido ", "PO DTPM procesado "}[n] + time.Now().Format("2006-01-02")
}
func rememberOutput() {
	v := strings.TrimSpace(text(fields[2]))
	if v == "" {
		return
	}
	outputFolder = filepath.Dir(v)
	name := filepath.Base(v)
	ext := filepath.Ext(name)
	if strings.EqualFold(ext, ".xlsx") || strings.EqualFold(ext, ".zip") {
		name = strings.TrimSuffix(name, ext)
	}
	outputNames[mode] = name
}
func tabOutput() string {
	name := outputNames[mode]
	if name == "" {
		name = defaultOutputName(mode)
	}
	return filepath.Join(outputFolder, name+outputExt())
}
func switchMode(n int) {
	taskLogs[mode] = text(logBox)
	rememberPOSelection()
	resetPOSelector()
	rememberOutput()
	for i := 0; i < 2; i++ {
		saved[mode][i] = text(fields[i])
	}
	mode = n
	names := [4][3]string{{"1. Excel base vigente (opcional)", "2. ZIP Anexos 1 (vacío = descargar PO)", "3. Archivo Excel de salida"}, {"1. Anexo 8 Excel o ZIP", "2. Referencia de códigos (Excel o ZIP)", "3. Excel consolidado"}, {"1. Anexo 4 Excel o ZIP (vacío = descargar PO vigente)", "2. Referencia Anexo 1/8 (opcional)", "3. Anexo 8 de salida"}, {"1. PO DTPM: URL o ZIP local (vacío = buscar vigente)", "2. Referencia de códigos (opcional)", "3. Anexo 8 de salida"}}
	for i := range fields {
		set(labels[i], names[n][i])
		if i == 2 {
			if outputFolder != "" {
				set(fields[i], tabOutput())
			} else {
				set(fields[i], "")
			}
		} else {
			set(fields[i], saved[n][i])
		}
		show := uintptr(5)
		for _, v := range []uintptr{labels[i], fields[i], buttons[i]} {
			user.NewProc("ShowWindow").Call(v, show)
		}
	}
	for i, v := range tabs {
		state := uintptr(0)
		if i == n {
			state = 1
		}
		send.Call(v, 0xF1, state, 0)
	}
	set(buttons[1], []string{"&ZIP…", "&Referencia…", "&Referencia…", "&Referencia…"}[n])
	set(buttons[3], []string{"PROCESAR ACTUALIZACIÓN", "CONSOLIDAR ANEXOS 8", "Convertir Anexo 4 a 8", "DESCARGAR Y PROCESAR PO"}[n])
	if logBox != 0 {
		set(logBox, taskLogs[n])
	}
	updateOutput()
	if selectorActive() && poCacheArchive != "" {
		populatePOSelector()
	}
}

type processResult struct {
	message, folder string
	ok              bool
}

var results = make(chan processResult, 1)

func openOutputFolder(folder string) error {
	p, e := filepath.Abs(folder)
	if e != nil {
		return e
	}
	st, e := os.Stat(p)
	if e != nil {
		return e
	}
	if !st.IsDir() {
		return fmt.Errorf("no es una carpeta: %s", p)
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	target, e := syscall.UTF16PtrFromString(p)
	if e != nil {
		return e
	}
	v, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW").Call(window, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1)
	runtime.KeepAlive(verb)
	runtime.KeepAlive(target)
	if v <= 32 {
		return fmt.Errorf("Explorador: código %d", v)
	}
	return nil
}

var taskLogs [4]string
var logs = make(chan string, 1024)

func ptr(s string) uintptr { p, _ := syscall.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }
func text(h uintptr) string {
	b := make([]uint16, 32768)
	getText.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b)
}
func set(h uintptr, s string) { setText.Call(h, ptr(s)) }
func appendLog(s string) {
	if busy && statusLine != 0 {
		if stopRequested.Load() {
			set(statusLine, "Cancelación solicitada. Esperando un punto seguro…")
		} else {
			set(statusLine, strings.SplitN(s, "\n", 2)[0])
		}
	}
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
	if i == 2 && folderOutput() {
		dir := pickFolder()
		if dir == "" {
			return ""
		}
		name := filepath.Base(tabOutput())
		if current := strings.TrimSpace(text(fields[2])); current != "" {
			name = filepath.Base(current)
		}
		return filepath.Join(dir, name)
	}
	b := make([]uint16, 32768)
	if !(mode == 3 && i == 0 && strings.HasPrefix(strings.ToLower(text(fields[i])), "https://")) {
		copy(b, syscall.StringToUTF16(text(fields[i])))
	}
	if i == 2 && strings.TrimSpace(text(fields[i])) == "" {
		name := tabOutput()
		copy(b, syscall.StringToUTF16(name))
	}
	filter := "Excel (*.xlsx)\x00*.xlsx\x00\x00"
	if i == 2 && wantsZip() {
		filter = "ZIP (*.zip)\x00*.zip\x00\x00"
		v := syscall.UTF16ToString(b)
		if v != "" {
			clear(b)
			copy(b, syscall.StringToUTF16(strings.TrimSuffix(v, filepath.Ext(v))+".zip"))
		}
	}
	if mode != 0 && (i == 0 || i == 1) {
		filter = "Excel o ZIP (*.xlsx;*.xlsm;*.zip)\x00*.xlsx;*.xlsm;*.zip\x00\x00"
	}
	if mode == 3 && i == 0 {
		filter = "ZIP (*.zip)\x00*.zip\x00\x00"
	}
	if i == 1 && mode == 0 {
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
		o.Flags = 0x80000 | 0x800
		o.FilterIndex = 1
		o.DefExt = ptr(strings.TrimPrefix(outputExt(), "."))
	}
	v, _, _ := p.Call(uintptr(unsafe.Pointer(&o)))
	runtime.KeepAlive(ff)
	runtime.KeepAlive(b)
	if v == 0 {
		return ""
	}
	chosen := syscall.UTF16ToString(b)
	if i == 2 && filepath.Ext(chosen) == "" {
		chosen += outputExt()
	}
	return chosen
}
func radioStyle(i int) uint32 {
	const pushRadio = 0x1009
	if i == 0 {
		return pushRadio | 0x20000
	}
	return pushRadio
}
func control(class, label string, style uint32, x, y, w, h, id int) uintptr {
	if class == "BUTTON" || class == "EDIT" || class == "LISTBOX" {
		style |= 0x10000
	}
	v, _, _ := create.Call(0, ptr(class), ptr(label), uintptr(style|0x50000000), uintptr(x), uintptr(y), uintptr(w), uintptr(h), window, uintptr(id), 0, 0)
	trackControl(window, v, x, y, w, h)
	return v
}
func wnd(h, m, w, l uintptr) uintptr {
	if layoutMessage(h, m, w, l) {
		return 0
	}
	switch m {
	case 0x111:
		id := int(w & 0xffff)
		if !busy && l == fields[2] && w>>16 == 0x300 {
			previewOutput()
			return 0
		}
		if !busy && l == fields[0] && w>>16 == 0x300 {
			updateReference()
			refreshPOSelector()
			return 0
		}
		if busy {
			if id == 105 {
				stopRequested.Store(true)
				enable.Call(stopButton, 0)
				appendLog("Cancelación solicitada; esperando punto seguro...")
			}
			return 0
		}
		if id == 312 && w>>16 == 1 {
			rememberPOSelection()
			updatePOCount()
			return 0
		}
		if id == 313 && poListOpen {
			v := uintptr(1)
			if len(selectedPOChoices()) == len(poChoices) {
				v = 0
			}
			send.Call(poList, 0x185, v, ^uintptr(0))
			rememberPOSelection()
			updatePOCount()
			return 0
		}
		if id == 310 && (selectorActive() || mode == 1) {
			if mode == 1 && !auto8 {
				auto8 = true
				updateOutput()
				if poCacheArchive != "" {
					populatePOSelector()
				}
			}
			if poCacheArchive != "" {
				if len(poChoices) == 0 {
					populatePOSelector()
				}
				showPOPicker()
				return 0
			}
			stopRequested.Store(false)
			selectorBusy(true)
			focus(stopButton)
			appendLog("DTPM publica un ZIP consolidado; se descargará temporalmente para listar anexos.")
			go func() {
				dir, e := os.MkdirTemp("", "redts-select-*")
				var archive string
				var choices []poChoice
				logger := func(s string) { logs <- s; post.Call(h, 0x8001, 0, 0) }
				if e == nil {
					archive, e = poDownload("", dir, logger)
				}
				if e == nil {
					choices, e = listPOChoices(archive, dir)
				}
				poQueryResults <- poQueryResult{dir, archive, choices, e}
				post.Call(h, 0x8003, 0, 0)
			}()
			return 0
		}
		if id == 311 && (selectorActive() || mode == 1) {
			resetPOSelector()
			if poCacheDir != "" {
				go os.RemoveAll(poCacheDir)
			}
			poCacheDir = ""
			poCacheArchive = ""
			cachedChoices = nil
			poSelections = [4]map[string]bool{}
			return 0
		}
		if id == 308 && mode == 2 {
			rememberPOSelection()
			include8 = !include8
			poSelections[mode] = nil
			updateOutput()
			if poCacheArchive != "" {
				populatePOSelector()
			}
			return 0
		}
		if id == 307 && mode == 1 {
			rememberPOSelection()
			auto8 = !auto8
			updateOutput()
			if auto8 && poCacheArchive != "" {
				populatePOSelector()
			}
			if !auto8 {
				resetPOSelector()
			}
			return 0
		}
		if id == 305 || id == 306 {
			poProducts[id-305] = !poProducts[id-305]
			updateOutput()
			return 0
		}
		if id == 304 {
			zipEnabled = !zipEnabled
			updateOutput()
			return 0
		}
		if id >= 301 && id <= 303 && mode != 0 {
			outputMode = id - 301
			updateOutput()
			return 0
		}
		if id >= 201 && id <= 204 {
			switchMode(id - 201)
			return 0
		}
		if id >= 101 && id <= 103 {
			i := id - 101
			if p := pick(i); p != "" {
				set(fields[i], p)
				if i == 2 {
					rememberOutput()
				} else if i == 0 && text(fields[2]) == "" {
					if outputFolder == "" {
						outputFolder = filepath.Dir(p)
					}
					set(fields[2], tabOutput())
				}
			}
			return 0
		}
		if id == 104 {
			a, b, c := text(fields[0]), text(fields[1]), text(fields[2])
			var chosen map[string]bool
			archive := ""
			if selectorActive() {
				if poCacheArchive == "" {
					msg("Consulte primero los anexos DTPM.", 0x30)
					return 0
				}
				if len(poChoices) == 0 {
					populatePOSelector()
				}
				chosen = selectedPOChoices()
				if len(chosen) == 0 {
					msg("Seleccione al menos un anexo DTPM.", 0x30)
					return 0
				}
				archive = poCacheArchive
				closePOList()
			}
			if automaticReference() {
				b = ""
			}
			if mode == 3 && !poProducts[0] && !poProducts[1] {
				msg("Seleccione al menos un producto.", 0x30)
				return 0
			}
			var expected []string
			if mode == 3 {
				var err error
				expected, err = parsePOInventory(text(poRosterEdit))
				if err != nil {
					msg(err.Error(), 0x30)
					return 0
				}
			}
			if (mode == 1 && !auto8 && a == "") || c == "" {
				if mode == 1 && !auto8 && a == "" {
					msg("Seleccione un Anexo 8 o active la descarga DTPM.", 0x30)
					focus(fields[0])
				} else {
					msg("Seleccione un destino para la exportación.", 0x30)
					focus(fields[2])
				}
				return 0
			}
			c = strings.TrimSpace(c)
			rememberOutput()
			if folderOutput() && filepath.Ext(c) == "" {
				c += ".xlsx"
			}
			if !strings.EqualFold(filepath.Ext(c), outputExt()) {
				msg("Seleccione un archivo de salida con extensión "+outputExt()+".", 0x30)
				return 0
			}
			stopRequested.Store(false)
			selectorBusy(true)
			set(logBox, "")
			appendLog("Preparando archivos…")
			focus(stopButton)
			mode, outputMode, auto8, include8, poCacheDir, poProducts, zip := mode, outputMode, auto8, include8, poCacheDir, poProducts, wantsZip()
			dest := c
			if !zip && mode == 3 {
				dest = strings.TrimSuffix(c, filepath.Ext(c)) + " - PO"
			} else if !zip && mode != 0 && outputMode == 1 {
				dest = strings.TrimSuffix(c, filepath.Ext(c)) + " - por unidad"
			}
			display := dest
			if !zip && mode != 0 && mode != 3 && outputMode == 2 {
				display += "\r\n" + strings.TrimSuffix(c, filepath.Ext(c)) + " - por unidad"
			}
			appendLog("Destino: " + display)
			go func() {
				const overwrite = false
				var notes []string
				logger := func(s string) {
					if strings.Contains(s, "Cobertura") || strings.Contains(s, "parcial") || strings.HasPrefix(s, "ADVERTENCIA:") || strings.HasPrefix(s, "Unidades procesadas:") {
						notes = append(notes, s)
					}
					logs <- s
					post.Call(h, 0x8001, 0, 0)
				}
				var e error
				run := func(target string) error {
					if mode == 0 {
						if a == "" {
							return processPO1WithReplace(b, target, overwrite, logger)
						}
						if strings.TrimSpace(b) == "" {
							return processPO1WithReplace("", target, overwrite, logger, a)
						}
						return process(a, b, target, logger, overwrite)
					}
					if mode == 1 && auto8 {
						return processAuto8Selected(a, b, target, outputMode, overwrite, logger, archive, chosen)
					}
					if mode == 2 && archive != "" {
						return processPOInput(poInput{archive: archive}, b, target, poCacheDir, outputMode, overwrite, !include8, logger, chosen)
					}
					if mode == 2 && include8 {
						return processMixed4(a, b, target, outputMode, overwrite, logger)
					}
					if mode == 3 || (mode == 2 && strings.TrimSpace(a) == "") {
						return processPO(a, b, target, outputMode, overwrite, logger, mode == 2)
					}
					return processDepartureOutput(a, target, mode == 2, outputMode, overwrite, logger, b)
				}
				if mode == 3 {
					e = integratedPO(a, b, dest, outputMode, overwrite, zip, poProducts, logger, expected)
				} else if zip {
					e = compressedOutput(c, overwrite, func(dir string) error {
						target := filepath.Join(dir, "Anexos 8 consolidado.xlsx")
						if outputMode == 1 {
							target = dir
						}
						return run(target)
					}, a, b)
				} else {
					e = run(dest)
				}
				e = reportBlockedUserCodes(e, c)
				s := "Actualización completada: " + display
				if len(notes) > 0 {
					s += "\r\n" + strings.Join(notes, "\r\n")
				}
				if errors.Is(e, context.Canceled) {
					s = "Proceso cancelado. Se conservó la exportación anterior."
				} else if e != nil {
					s = "ERROR: " + e.Error()
				}
				folder := filepath.Dir(c)
				if !zip && (mode == 3 || mode != 0 && outputMode == 1) {
					folder = dest
				}
				results <- processResult{message: s, folder: folder, ok: e == nil}
				post.Call(h, 0x8002, 0, 0)
			}()
			return 0
		}
	case 0x8004:
		path := <-replacementPath
		replacementAnswer <- (checkStop() == nil && msg("¿Autoriza reemplazar archivos de salida?\r\n"+path+"\r\nSi responde No, se detendrá el proceso.", 0x124) == 6)
		return 0
	case 0x8001:
		for {
			select {
			case s := <-logs:
				appendLog(s)
			default:
				return 0
			}
		}
	case 0x8003:
		r := <-poQueryResults
		selectorBusy(false)
		if r.err != nil {
			if r.dir != "" {
				go os.RemoveAll(r.dir)
			}
			appendLog("Consulta DTPM: " + r.err.Error())
			focus(poSelectButton)
			if !errors.Is(r.err, context.Canceled) {
				msg("No se pudo consultar DTPM. "+r.err.Error()+"\r\nPuede seleccionar un ZIP local.", 0x30)
			}
			return 0
		}
		poCacheDir = r.dir
		poCacheArchive = r.archive
		cachedChoices = r.choices
		populatePOSelector()
		showPOPicker()
		return 0
	case 0x8002:
		result := <-results
		s := result.message
		appendLog(s)
		selectorBusy(false)
		focus(buttons[3])
		updateOutput()
		flags := uintptr(0x40)
		if strings.HasPrefix(s, "ERROR") {
			flags = 0x10
		}
		msg(s, flags)
		if result.ok {
			if e := openOutputFolder(result.folder); e != nil {
				appendLog("ADVERTENCIA: archivos guardados, no se pudo abrir la carpeta: " + e.Error())
				msg("Archivos guardados. No se pudo abrir la carpeta: "+result.folder, 0x30)
			}
		}
		return 0
	case 0x10:
		if busy {
			msg("Espere a que termine el proceso.", 0x30)
			return 0
		}
	case 2:
		if poCacheDir != "" {
			os.RemoveAll(poCacheDir)
		}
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

var replacementPath = make(chan string, 1)
var replacementAnswer = make(chan bool, 1)

func main() {
	confirmReplacement = func(path string) bool {
		if checkStop() != nil {
			return false
		}
		replacementPath <- path
		if ok, _, _ := post.Call(window, 0x8004, 0, 0); ok == 0 {
			<-replacementPath
			return false
		}
		return <-replacementAnswer
	}

	runtime.LockOSThread()
	initDPI()
	icc := [2]uint32{8, 0x20}
	syscall.NewLazyDLL("comctl32.dll").NewProc("InitCommonControlsEx").Call(uintptr(unsafe.Pointer(&icc[0])))
	ole := syscall.NewLazyDLL("ole32.dll")
	if hr, _, _ := ole.NewProc("OleInitialize").Call(0); int32(hr) >= 0 {
		defer ole.NewProc("OleUninitialize").Call()
	}
	inst, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	cursor, _, _ := user.NewProc("LoadCursorW").Call(0, 32512)
	cls := ptr("REDTSUpdaterV2")
	appIcon, _, _ := user.NewProc("LoadIconW").Call(inst, 1)
	c := wc{Icon: appIcon, Proc: syscall.NewCallback(wnd), Instance: inst, Cursor: cursor, Background: 6, Class: cls}
	v, _, e := user.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&c)))
	if v == 0 {
		fmt.Println(e)
		return
	}
	window, _, _ = create.Call(0, cls, ptr("RED-TS Updater | "+appVersion+" | MIT - xDraker"), 0x00FF0000, 100, 100, 850, 795, 0, 0, inst, 0)
	if window == 0 {
		return
	}
	if appIcon != 0 {
		sendIcon := user.NewProc("SendMessageW")
		sendIcon.Call(window, 0x0080, 0, appIcon)
		sendIcon.Call(window, 0x0080, 1, appIcon)
	}
	startForm(window, 830, 755)
	for i, n := range []string{"Anexo 1", "Anexo 8", "Anexo 4 → 8", "PO DTPM"} {
		tabs[i] = control("BUTTON", n, radioStyle(i), 20+i*199, 15, 193, 32, 201+i)
	}
	for i, label := range []string{"1. Excel base vigente", "2. ZIP con Anexos N°1", "3. Archivo Excel de salida"} {
		y := 65 + i*75
		labels[i] = control("STATIC", label, 0x20000, 20, y, 790, 20, 0)
		fields[i] = control("EDIT", "", 0x800000|0x80, 20, y+24, 650, 28, 0)
		buttons[i] = control("BUTTON", []string{"&Origen…", "&Referencia…", "&Destino…"}[i], 0, 680, y+24, 130, 28, 101+i)
	}
	poRosterLabel = control("STATIC", "2. Unidades esperadas de una nómina externa (ej. U2,U8; vacío = automático/parcial)", 0, 20, 140, 790, 20, 0)
	poRosterEdit = control("EDIT", "", 0x800000|0x10000|0x80, 20, 164, 790, 28, 309)
	for i, n := range []string{"Consolidado", "Por unidad", "Ambos"} {
		outputButtons[i] = control("BUTTON", n, radioStyle(i), 20+i*265, 290, 250, 32, 301+i)
	}
	zipButton = control("BUTTON", "Comprimir archivos de salida en ZIP", 0x20003, 24, 338, 500, 25, 304)
	include8Check = control("BUTTON", "Incluir Anexos 8 originales de U2 a U5", 3, 24, 368, 760, 25, 308)
	auto8Check = control("BUTTON", "Descargar Anexos 8 vigentes desde DTPM (U2 a U5)", 3, 24, 368, 760, 25, 307)
	poChecks[0] = control("BUTTON", "Generar horarios RED/TS (Anexo 1)", 3, 24, 368, 370, 25, 305)
	poChecks[1] = control("BUTTON", "Generar Anexo 8", 3, 410, 368, 380, 25, 306)
	poSelectButton = control("BUTTON", "Consultar anexos DTPM...", 0, 24, 395, 550, 25, 310)
	poRefreshButton = control("BUTTON", "Descartar caché", 0, 590, 395, 220, 25, 311)
	poList = control("LISTBOX", "", 0x800000|0x200000|0x8|0x10000|1, 20, 545, 790, 190, 312)
	poAllButton = control("BUTTON", "Seleccionar / desmarcar todos", 0, 20, 515, 790, 26, 313)
	buttons[3] = control("BUTTON", "PROCESAR ACTUALIZACIÓN", 0, 20, 430, 520, 45, 104)
	stopButton = control("BUTTON", "DETENER PROCESO", 0, 555, 430, 255, 45, 105)
	enable.Call(stopButton, 0)
	statusLine = control("STATIC", "Registro del proceso", 0x4000|0x80, 20, 487, 575, 22, 0)
	progress = control("msctls_progress32", "", 8, 605, 488, 205, 16, 0)
	user.NewProc("ShowWindow").Call(progress, 0)
	logBox = control("EDIT", "", 0x800000|0x200000|0x804|0x40, 20, 515, 790, 220, 0)
	user.NewProc("SetWindowPos").Call(poList, 0, 0, 0, 0, 0, 0x13)
	user.NewProc("SetWindowPos").Call(poAllButton, 0, 0, 0, 0, 0, 0x13)
	switchMode(0)
	forms[window].layout(window)
	user.NewProc("ShowWindow").Call(window, 5)
	focus(tabs[0])
	var m winmsg
	for {
		r, _, _ := user.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if dialogKey(&m) {
			continue
		}
		user.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
		user.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
	}
}

func processAuto8(source, reference, dest string, output int, overwrite bool, log func(string)) error {
	return processAuto8Selected(source, reference, dest, output, overwrite, log, "", nil)
}
func processAuto8Selected(source, reference, dest string, output int, overwrite bool, log func(string), archive string, chosen map[string]bool) error {
	dir, e := os.MkdirTemp("", "redts-auto8-*")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	if archive == "" {
		archive, e = poDownload("", dir, log)
		if e != nil {
			return e
		}
	}
	selected := filepath.Join(dir, "anexos8.zip")
	f, e := os.Create(selected)
	if e != nil {
		return e
	}
	z := zip.NewWriter(f)
	found := map[string]bool{}
	budget := poMaxBytes
	e = poWalk(archive, "", dir, 0, &budget, func(entry *zip.File, name string) error {
		u := poUnit(name)
		if (u != "2" && u != "3" && u != "4" && u != "5") || poAnnex(name) != 8 {
			return nil
		}
		if chosen != nil && !chosen[name] {
			return nil
		}
		if found[u] {
			return fmt.Errorf("U%s: Anexo 8 duplicado", u)
		}
		if entry.UncompressedSize64 > 512<<20 {
			return fmt.Errorf("Excel demasiado grande: %s", name)
		}
		rd, e := entry.Open()
		if e != nil {
			return e
		}
		defer rd.Close()
		w, e := z.Create("U" + u + " - Anexo 8" + filepath.Ext(name))
		if e != nil {
			return e
		}
		if e = poCopy(w, io.Reader(rd), int64(entry.UncompressedSize64), nil); e != nil {
			return e
		}
		found[u] = true
		log("Seleccionado: " + name)
		return nil
	})
	if e == nil {
		e = appendLocal8(z, source, dir, log)
	}
	ce := z.Close()
	fe := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if fe != nil {
		return fe
	}
	if chosen != nil {
		var missing []string
		for _, u := range []string{"2", "3", "4", "5"} {
			if !found[u] {
				missing = append(missing, "U"+u)
			}
		}
		if len(missing) > 0 {
			log("Selección parcial de Anexos 8. Fuera de la selección DTPM: " + strings.Join(missing, ", "))
		} else {
			log("Cobertura de Anexos 8 verificada de U2 a U5.")
		}
		if len(found) != len(chosen) {
			return fmt.Errorf("faltan anexos seleccionados en el ZIP temporal")
		}
	}
	if chosen == nil {
		for _, u := range []string{"2", "3", "4", "5"} {
			if !found[u] {
				return fmt.Errorf("Falta Anexo 8 de U%s en PO vigente", u)
			}
		}
	}
	return processDepartureOutputWithInputs(selected, dest, false, output, overwrite, log, []string{source}, reference, archive)
}

func processMixed4(source, reference, dest string, output int, overwrite bool, log func(string)) error {
	source = strings.TrimSpace(source)
	if source == "" {
		return processPO("", reference, dest, output, overwrite, log, false)
	}
	if !strings.EqualFold(filepath.Ext(source), ".zip") {
		return fmt.Errorf("Para incluir U2 a U5, seleccione el ZIP completo del PO o deje el origen vacío para descargarlo")
	}
	return processPO(source, reference, dest, output, overwrite, log, false)
}

func appendLocal8(z *zip.Writer, source, dir string, log func(string)) error {
	source = strings.TrimSpace(source)
	if source == "" {
		return nil
	}
	count := 0
	add := func(name string, rd io.Reader, size int64) error {
		if e := checkStop(); e != nil {
			return e
		}
		if size > 512<<20 {
			return fmt.Errorf("Excel demasiado grande: %s", name)
		}
		count++
		w, e := z.Create(fmt.Sprintf("local/%04d-%s", count, filepath.Base(name)))
		if e != nil {
			return e
		}
		if e = poCopy(w, rd, size, nil); e != nil {
			return e
		}
		log("Anexo local añadido: " + name)
		return nil
	}
	switch strings.ToLower(filepath.Ext(source)) {
	case ".zip":
		budget := poMaxBytes
		if e := poWalk(source, "", dir, 0, &budget, func(entry *zip.File, name string) error {
			if strings.HasPrefix(filepath.Base(name), "~$") {
				return nil
			}
			rd, e := entry.Open()
			if e != nil {
				return e
			}
			defer rd.Close()
			return add(name, rd, int64(entry.UncompressedSize64))
		}); e != nil {
			return e
		}
	case ".xlsx", ".xlsm":
		f, e := os.Open(source)
		if e != nil {
			return e
		}
		defer f.Close()
		st, e := f.Stat()
		if e != nil {
			return e
		}
		if e = add(source, f, st.Size()); e != nil {
			return e
		}
	default:
		return fmt.Errorf("Seleccione un Excel o ZIP de Anexos 8 adicionales")
	}
	if count == 0 {
		return fmt.Errorf("No se encontraron Anexos 8 adicionales en %s", source)
	}
	return nil
}
