package main

import (
	"fmt"
 "archive/zip"
 "io"
 "context"
 "errors"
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
var stopButton uintptr
var outputMode=1
var zipButton uintptr
var zipEnabled=true
var poProducts=[2]bool{true,true}
var poChecks [2]uintptr
var auto8 bool
var auto8Check uintptr
var include8 bool
var include8Check uintptr
func wantsZip()bool{return zipEnabled&&(mode==3||mode!=0&&outputMode!=0)}
func outputExt()string{if wantsZip(){return ".zip"};return ".xlsx"}
var outputButtons [3]uintptr
func automaticReference()bool{return mode==3||mode==1&&auto8||mode==2&&(include8||strings.TrimSpace(text(fields[0]))=="")}
func updateReference(){show:=uintptr(5);if automaticReference(){show=0};if mode!=0{set(labels[1],"2. Referencia adicional de códigos TS/Usuario (opcional)")};for _,v:=range []uintptr{labels[1],fields[1],buttons[1]}{user.NewProc("ShowWindow").Call(v,show)}}
func updateOutput(){
 updateReference()
 for i,v:=range outputButtons{show:=uintptr(0);if mode!=0{show=5};user.NewProc("ShowWindow").Call(v,show);state:=uintptr(0);if i==outputMode{state=1};send.Call(v,0xF1,state,0)}
 show:=uintptr(0);if mode==3||mode!=0&&outputMode!=0{show=5};user.NewProc("ShowWindow").Call(zipButton,show);state:=uintptr(0);if zipEnabled{state=1};send.Call(zipButton,0xF1,state,0)
 for i,v:=range poChecks{show:=uintptr(0);if mode==3{show=5};user.NewProc("ShowWindow").Call(v,show);state:=uintptr(0);if poProducts[i]{state=1};send.Call(v,0xF1,state,0)}
 show8:=uintptr(0);checked8:=uintptr(0);if mode==1{show8=5;if auto8{checked8=1;set(labels[0],"1. Anexo 8 adicional Excel o ZIP (opcional)");enable.Call(fields[0],1);enable.Call(buttons[0],1)}else{set(labels[0],"1. Anexo 8 Excel o ZIP");enable.Call(fields[0],1);enable.Call(buttons[0],1)}}else{enable.Call(fields[0],1);enable.Call(buttons[0],1)};user.NewProc("ShowWindow").Call(auto8Check,show8);send.Call(auto8Check,0xF1,checked8,0)
 showInclude:=uintptr(0);stateInclude:=uintptr(0);if mode==2{showInclude=5};if include8{stateInclude=1};user.NewProc("ShowWindow").Call(include8Check,showInclude);send.Call(include8Check,0xF1,stateInclude,0)
 set(labels[2],"3. Archivo de salida ("+outputExt()+")");if v:=text(fields[2]);v!=""{ext:=filepath.Ext(v);if strings.EqualFold(ext,".xlsx")||strings.EqualFold(ext,".zip"){set(fields[2],strings.TrimSuffix(v,ext)+outputExt())}}
}
func pickFolder()string{var b [32768]uint16;type browse struct{owner,root,display,title uintptr;flags uint32;callback,param uintptr;image int32};x:=browse{owner:window,display:uintptr(unsafe.Pointer(&b[0])),title:ptr("Seleccione carpeta de salida"),flags:0x41};shell:=syscall.NewLazyDLL("shell32.dll");p,_,_:=shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&x)));if p==0{return ""};defer syscall.NewLazyDLL("ole32.dll").NewProc("CoTaskMemFree").Call(p);v,_,_:=shell.NewProc("SHGetPathFromIDListW").Call(p,uintptr(unsafe.Pointer(&b[0])));if v==0{return ""};return syscall.UTF16ToString(b[:])}

var mode int
var labels [3]uintptr
var tabs [4]uintptr
var saved [4][3]string
var outputFolder string
var outputNames [4]string
func defaultOutputName(n int) string {return []string{"Horarios RED-TS actualizado ","Anexos 8 consolidado ","Anexo 8 convertido ","PO DTPM procesado "}[n]+time.Now().Format("2006-01-02")}
func rememberOutput(){v:=strings.TrimSpace(text(fields[2]));if v==""{return};outputFolder=filepath.Dir(v);name:=filepath.Base(v);ext:=filepath.Ext(name);if strings.EqualFold(ext,".xlsx")||strings.EqualFold(ext,".zip"){name=strings.TrimSuffix(name,ext)};outputNames[mode]=name}
func tabOutput()string{name:=outputNames[mode];if name==""{name=defaultOutputName(mode)};return filepath.Join(outputFolder,name+outputExt())}
func switchMode(n int) {
 rememberOutput();for i:=0;i<2;i++ {saved[mode][i]=text(fields[i])};mode=n
 names:= [4][3]string{{"1. Excel base vigente (opcional)","2. ZIP Anexos 1 (vacío = descargar PO)","3. Archivo Excel de salida"},{"1. Anexo 8 Excel o ZIP","2. Referencia de códigos (Excel o ZIP)","3. Excel consolidado"},{"1. Anexo 4 Excel o ZIP (vacío = descargar PO vigente)","2. Referencia Anexo 1/8 (opcional)","3. Anexo 8 de salida"},{"1. PO DTPM: URL o ZIP local (vacío = buscar vigente)","2. Referencia de códigos (opcional)","3. Anexo 8 de salida"}}
 for i:=range fields {set(labels[i],names[n][i]);if i==2{if outputFolder!=""{set(fields[i],tabOutput())}else{set(fields[i],"")}}else{set(fields[i],saved[n][i])};show:=uintptr(5);for _,v:=range []uintptr{labels[i],fields[i],buttons[i]}{user.NewProc("ShowWindow").Call(v,show)}}
 for i,v:=range tabs {state:=uintptr(0);if i==n{state=1};send.Call(v,0xF1,state,0)}
 set(buttons[3],[]string{"PROCESAR ACTUALIZACIÓN","CONSOLIDAR ANEXOS 8","CONVERTIR ANEXO 4 A 8 (AUTO / MANUAL)","DESCARGAR Y PROCESAR PO"}[n]);set(logBox,"");updateOutput()
}
type processResult struct { message, folder string; ok bool }
var results = make(chan processResult, 1)
func openOutputFolder(folder string) error {
 p,e:=filepath.Abs(folder);if e!=nil{return e};st,e:=os.Stat(p);if e!=nil{return e};if !st.IsDir(){return fmt.Errorf("no es una carpeta: %s",p)}
 verb,_:=syscall.UTF16PtrFromString("open");target,e:=syscall.UTF16PtrFromString(p);if e!=nil{return e}
 v,_,_:=syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW").Call(window,uintptr(unsafe.Pointer(verb)),uintptr(unsafe.Pointer(target)),0,0,1);runtime.KeepAlive(verb);runtime.KeepAlive(target);if v<=32{return fmt.Errorf("Explorador: código %d",v)};return nil
}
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
	if !(mode==3&&i==0&&strings.HasPrefix(strings.ToLower(text(fields[i])),"https://")) {copy(b, syscall.StringToUTF16(text(fields[i])))}
	if i==2 && strings.TrimSpace(text(fields[i]))=="" {
        name:=tabOutput()
        copy(b,syscall.StringToUTF16(name))
    }
    filter := "Excel (*.xlsx)\x00*.xlsx\x00\x00"
 if i==2&&wantsZip(){filter="ZIP (*.zip)\x00*.zip\x00\x00";v:=syscall.UTF16ToString(b);if v!=""{clear(b);copy(b,syscall.StringToUTF16(strings.TrimSuffix(v,filepath.Ext(v))+".zip"))}}
	if mode != 0 && (i == 0 || i == 1) { filter = "Excel o ZIP (*.xlsx;*.xlsm;*.zip)\x00*.xlsx;*.xlsm;*.zip\x00\x00" }
	if mode==3&&i==0 {filter = "ZIP (*.zip)\x00*.zip\x00\x00"}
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
		o.Flags = 0x80000 | 0x800 | 2
        o.FilterIndex=1
        o.DefExt=ptr(strings.TrimPrefix(outputExt(),"."))
	}
	v, _, _ := p.Call(uintptr(unsafe.Pointer(&o)))
	runtime.KeepAlive(ff)
	runtime.KeepAlive(b)
	if v == 0 {
		return ""
	}
	chosen:=syscall.UTF16ToString(b)
 if i==2 && filepath.Ext(chosen)=="" {chosen+=outputExt()}
 return chosen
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
 if !busy&&l==fields[0]&&w>>16==0x300{updateReference();return 0}
		if busy {
            if id==105 {stopRequested.Store(true);enable.Call(stopButton,0);appendLog("Cancelación solicitada; esperando punto seguro...")}
			return 0
		}
		if id==308&&mode==2{include8=!include8;updateOutput();return 0}
 if id==307&&mode==1{auto8=!auto8;updateOutput();return 0}
 if id==305||id==306{poProducts[id-305]=!poProducts[id-305];updateOutput();return 0}
 if id==304{zipEnabled=!zipEnabled;updateOutput();return 0}
 if id>=301&&id<=303&&mode!=0{outputMode=id-301;updateOutput();return 0}
        if id>=201 && id<=204 {switchMode(id-201);return 0}
		if id >= 101 && id <= 103 {
			i := id - 101
			if p := pick(i); p != "" {
				set(fields[i], p)
				if i==2{rememberOutput()}else if i==0&&text(fields[2])==""{if outputFolder==""{outputFolder=filepath.Dir(p)};set(fields[2],tabOutput())}
			}
			return 0
		}
		if id == 104 {
			a, b, c := text(fields[0]), text(fields[1]), text(fields[2])
 if automaticReference(){b=""}
			if mode==3&&!poProducts[0]&&!poProducts[1]{msg("Seleccione al menos un producto.",0x30);return 0}
 if (mode==1 && !auto8 && a == "") || c == "" {
				msg("Seleccione los archivos requeridos.", 0x30)
				return 0
			}
			c=strings.TrimSpace(c)
 rememberOutput()
 if !strings.EqualFold(filepath.Ext(c),outputExt()){msg("Seleccione un archivo de salida con extensión "+outputExt()+".",0x30);return 0}
 if st,e:=os.Stat(c);e==nil&&st.IsDir(){msg("El destino debe ser un archivo Excel, no una carpeta.",0x30);return 0}
 overwrite:=false
            if mode!=0 {overwrite=msg("¿Autoriza reemplazar archivos de salida existentes? Si responde No, se detendrá si existe alguno.",0x24)==6} else if _, e := os.Stat(c); e == nil && msg("¿Reemplazar el archivo de salida?", 0x24) != 6 {
				return 0
			}
			stopRequested.Store(false)
            busy = true
            enable.Call(include8Check,0);enable.Call(auto8Check,0);enable.Call(stopButton,1);enable.Call(zipButton,0);for _,v:=range poChecks{enable.Call(v,0)}
			for _, v := range append(append(append(buttons[:],tabs[:]...),outputButtons[:]...),fields[:]...) {
				enable.Call(v, 0)
			}
			set(logBox, "")
			go func() {
				logger := func(s string) { logs <- s; post.Call(h, 0x8001, 0, 0) }; dest:=c;if mode!=0&&outputMode==1{dest=strings.TrimSuffix(c,filepath.Ext(c))+" - por unidad"}; var e error
                run:=func(target string)error{if mode==0{if a==""{return processPO1(b,target,logger)};if strings.TrimSpace(b)==""{return updatePO1(a,target,logger)};return process(a,b,target,logger)};if mode==1&&auto8{return processAuto8(a,b,target,outputMode,overwrite,logger)};if mode==2&&include8{return processMixed4(a,b,target,outputMode,overwrite,logger)};if mode==3||(mode==2&&strings.TrimSpace(a)==""){return processPO(a,b,target,outputMode,overwrite,logger,mode==2)};return processDepartureOutput(a,target,mode==2,outputMode,overwrite,logger,b)}
                if mode==3{dest=c;if !wantsZip(){dest=strings.TrimSuffix(c,filepath.Ext(c))+" - PO"};e=integratedPO(a,b,dest,outputMode,overwrite,wantsZip(),poProducts,logger)}else if wantsZip(){dest=c;e=compressedOutput(c,overwrite,func(dir string)error{target:=filepath.Join(dir,"Anexos 8 consolidado.xlsx");if outputMode==1{target=dir};return run(target)})}else{e=run(dest)}
				s := "Actualización completada: " + dest
				if errors.Is(e,context.Canceled){s="Proceso cancelado. Los archivos ya guardados se conservan."}else if e != nil {
					s = "ERROR: " + e.Error()
				}
				folder:=filepath.Dir(c);if !wantsZip()&&(mode==3||mode!=0&&outputMode==1){folder=dest}
                results <- processResult{message:s,folder:folder,ok:e==nil}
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
		result := <-results
        s:=result.message
		appendLog(s)
		busy = false
        enable.Call(include8Check,1);enable.Call(auto8Check,1);enable.Call(stopButton,0);enable.Call(zipButton,1);for _,v:=range poChecks{enable.Call(v,1)}
		for _, v := range append(append(append(buttons[:],tabs[:]...),outputButtons[:]...),fields[:]...) {
			enable.Call(v, 1)
		}
		updateOutput()
 flags := uintptr(0x40)
		if strings.HasPrefix(s, "ERROR") {
			flags = 0x10
		}
		msg(s, flags)
        if result.ok {if e:=openOutputFolder(result.folder);e!=nil{appendLog("ADVERTENCIA: archivos guardados, no se pudo abrir la carpeta: "+e.Error());msg("Archivos guardados. No se pudo abrir la carpeta: "+result.folder,0x30)}}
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
	appIcon, _, _ := user.NewProc("LoadIconW").Call(inst, 1)
	c := wc{Icon: appIcon, Proc: syscall.NewCallback(wnd), Instance: inst, Cursor: cursor, Background: 6, Class: cls}
	v, _, e := user.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&c)))
	if v == 0 {
		fmt.Println(e)
		return
	}
	window, _, _ = create.Call(0, cls, ptr("RED-TS Updater | v2.4.0 Preview | MIT - xDraker"), 0x00CA0000, 100, 100, 850, 795, 0, 0, inst, 0)
	if window == 0 {
		return
	}
	if appIcon != 0 {
		sendIcon := user.NewProc("SendMessageW")
		sendIcon.Call(window, 0x0080, 0, appIcon)
		sendIcon.Call(window, 0x0080, 1, appIcon)
	}
	for i,n:=range []string{"Anexo 1","Anexo 8","Anexo 4 → 8","PO DTPM"} {tabs[i]=control("BUTTON",n,0x1003,20+i*199,15,193,32,201+i)}
	for i, label := range []string{"1. Excel base vigente", "2. ZIP con Anexos N°1", "3. Archivo Excel de salida"} {
		y := 65 + i*75
		labels[i]=control("STATIC", label, 0, 20, y, 790, 20, 0)
		fields[i] = control("EDIT", "", 0x800000|0x80, 20, y+24, 650, 28, 0)
		buttons[i] = control("BUTTON", "Examinar...", 0, 680, y+24, 130, 28, 101+i)
	}
	for i,n:=range []string{"Consolidado","Por unidad","Ambos"}{outputButtons[i]=control("BUTTON",n,0x1003,20+i*265,290,250,32,301+i)}
 zipButton=control("BUTTON","Comprimir archivos de salida en ZIP",0x0003,24,338,500,25,304)
 include8Check=control("BUTTON","Incluir Anexos 8 originales de U2 a U5",3,24,368,760,25,308)
 auto8Check=control("BUTTON","Descargar Anexos 8 vigentes desde DTPM (U2 a U5)",3,24,368,760,25,307)
 poChecks[0]=control("BUTTON","Generar horarios RED/TS (Anexo 1)",3,24,368,370,25,305)
 poChecks[1]=control("BUTTON","Generar Anexo 8",3,410,368,380,25,306)
 buttons[3] = control("BUTTON", "PROCESAR ACTUALIZACIÓN", 0, 20, 422, 520, 45, 104)
	stopButton=control("BUTTON","DETENER PROCESO",0,555,422,255,45,105);enable.Call(stopButton,0)
 control("STATIC", "RESULTADO Y REGISTRO DEL PROCESO", 0, 20, 487, 790, 22, 0)
	logBox = control("EDIT", "", 0x800000|0x200000|0x804|0x40, 20, 515, 790, 220, 0)
	switchMode(0)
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

func integratedPO(source,reference,dest string,output int,overwrite,compress bool,products [2]bool,log func(string))error{
 source=strings.TrimSpace(source)
 dir,e:=os.MkdirTemp("","redts-integral-*");if e!=nil{return e};defer os.RemoveAll(dir)
 archive:=source
 if source==""||strings.HasPrefix(strings.ToLower(source),"https://"){archive,e=poDownload(source,dir,log);if e!=nil{return e}}
 a,_:=filepath.Abs(archive);b,_:=filepath.Abs(dest);if strings.EqualFold(a,b){return fmt.Errorf("salida igual al ZIP de origen")}
 run:=func(target string)error{
 if products[0]{log("Generando horarios RED/TS");if e:=processPO1(archive,filepath.Join(target,"Horarios RED-TS.xlsx"),log);e!=nil{return e}}
 if products[1]{log("Generando Anexos 8");p:=filepath.Join(target,"Anexos 8 consolidado.xlsx");if output==1{p=filepath.Join(target,"Anexos 8 por unidad")};if e:=processPO(archive,reference,p,output,overwrite,log);e!=nil{return e}}
 return nil}
 if compress{return compressedOutput(dest,overwrite,run)}
 if _,e:=os.Stat(dest);e==nil{return fmt.Errorf("la carpeta de salida ya existe: %s; elija otro nombre",dest)}else if !os.IsNotExist(e){return e}
 if e=os.MkdirAll(filepath.Dir(dest),0755);e!=nil{return e}
 stage,e:=os.MkdirTemp(filepath.Dir(dest),"redts-integral-*");if e!=nil{return e};defer os.RemoveAll(stage)
 if e=run(stage);e!=nil{return e};if e=checkStop();e!=nil{return e};return os.Rename(stage,dest)
}

func processAuto8(source,reference,dest string,output int,overwrite bool,log func(string))error{
 dir,e:=os.MkdirTemp("","redts-auto8-*");if e!=nil{return e};defer os.RemoveAll(dir)
 archive,e:=poDownload("",dir,log);if e!=nil{return e}
 selected:=filepath.Join(dir,"anexos8.zip")
 f,e:=os.Create(selected);if e!=nil{return e}
 z:=zip.NewWriter(f);found:=map[string]bool{};budget:=poMaxBytes
 e=poWalk(archive,"",dir,0,&budget,func(entry *zip.File,name string)error{
 u:=poUnit(name);if (u!="2"&&u!="3"&&u!="4"&&u!="5")||poAnnex(name)!=8{return nil}
 if found[u]{return fmt.Errorf("U%s: Anexo 8 duplicado",u)}
 if entry.UncompressedSize64>512<<20{return fmt.Errorf("Excel demasiado grande: %s",name)}
 rd,e:=entry.Open();if e!=nil{return e};defer rd.Close()
 w,e:=z.Create("U"+u+" - Anexo 8"+filepath.Ext(name));if e!=nil{return e}
 if e=poCopy(w,io.Reader(rd),int64(entry.UncompressedSize64),nil);e!=nil{return e}
 found[u]=true;log("Seleccionado: "+name);return nil
 })
 if e==nil{e=appendLocal8(z,source,dir,log)}
 ce:=z.Close();fe:=f.Close();if e!=nil{return e};if ce!=nil{return ce};if fe!=nil{return fe}
 for _,u:=range []string{"2","3","4","5"}{if !found[u]{return fmt.Errorf("Falta Anexo 8 de U%s en PO vigente",u)}}
 return processDepartureOutput(selected,dest,false,output,overwrite,log,reference,archive)
}

func processMixed4(source,reference,dest string,output int,overwrite bool,log func(string))error{
 source=strings.TrimSpace(source)
 if source==""{return processPO("",reference,dest,output,overwrite,log,false)}
 if !strings.EqualFold(filepath.Ext(source),".zip"){return fmt.Errorf("Para incluir U2 a U5, seleccione el ZIP completo del PO o deje el origen vacío para descargarlo")}
 return processPO(source,reference,dest,output,overwrite,log,false)
}

func appendLocal8(z *zip.Writer,source,dir string,log func(string))error{
 source=strings.TrimSpace(source);if source==""{return nil}
 count:=0
 add:=func(name string,rd io.Reader,size int64)error{
 if e:=checkStop();e!=nil{return e}
 if size>512<<20{return fmt.Errorf("Excel demasiado grande: %s",name)}
 count++;w,e:=z.Create(fmt.Sprintf("local/%04d-%s",count,filepath.Base(name)));if e!=nil{return e}
 if e=poCopy(w,rd,size,nil);e!=nil{return e};log("Anexo local añadido: "+name);return nil
 }
 switch strings.ToLower(filepath.Ext(source)){
 case ".zip":
 budget:=poMaxBytes
 if e:=poWalk(source,"",dir,0,&budget,func(entry *zip.File,name string)error{
 if strings.HasPrefix(filepath.Base(name),"~$"){return nil}
 rd,e:=entry.Open();if e!=nil{return e};defer rd.Close()
 return add(name,rd,int64(entry.UncompressedSize64))
 });e!=nil{return e}
 case ".xlsx",".xlsm":
 f,e:=os.Open(source);if e!=nil{return e};defer f.Close();st,e:=f.Stat();if e!=nil{return e};if e=add(source,f,st.Size());e!=nil{return e}
 default:return fmt.Errorf("Seleccione un Excel o ZIP de Anexos 8 adicionales")
 }
 if count==0{return fmt.Errorf("No se encontraron Anexos 8 adicionales en %s",source)}
 return nil
}
