package main

import (
	"archive/zip"
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

)

const poPage = "https://www.dtpm.cl/index.php/programa-de-operacion"
const poAlternatePage = "https://dtpm.cl/index.php/sed-ut-perspiciatis-unde"
const poMaxBytes int64 = 4 << 30

var poAnchor = regexp.MustCompile("(?is)<a\\b[^>]*?\\bhref\\s*=\\s*(?:\"([^\"]+)\"|'([^']+)'|([^\\s>]+))[^>]*>(.*?)</a\\s*>")
var poTag = regexp.MustCompile("(?s)<[^>]*>")
var poUnitPattern = regexp.MustCompile("(?i)(?:^|[^a-z0-9])(?:u|unidad(?:[ _-]+de[ _-]+(?:negocio|servicio))?)[ _.-]*0*([0-9]{1,2})(?:[^0-9a-z]|$)")
var poAnnexPattern = regexp.MustCompile("(?i)(?:^|[^a-z0-9])anexo[ _.-]*(?:po[ _.-]*)?(?:n[°ºo.]?[ _.-]*)?0*([0-9]{1,2})(?:[^0-9a-z]|$)")

func poOfficial(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && u.User == nil && (u.Host == "dtpm.cl" || u.Host == "www.dtpm.cl")
}

func findPOZip(page, document string) (string, error) {
	base, e := url.Parse(page)
	if e != nil || !poOfficial(base) { return "", fmt.Errorf("página DTPM inválida") }
	found := map[string]bool{}
	for _, m := range poAnchor.FindAllStringSubmatch(document, -1) {
		label := headerKey(html.UnescapeString(poTag.ReplaceAllString(m[4], " ")))
		if label != "consolidadopovigente" && label != "poconsolidado" && label != "poconsolidadovigente" && label != "consolidadopo" { continue }
		link := m[1]+m[2]+m[3]
		u, e := base.Parse(html.UnescapeString(strings.TrimSpace(link)))
		if e == nil && poOfficial(u) && strings.EqualFold(path.Ext(u.Path), ".zip") { u.Fragment = ""; found[u.String()] = true }
	}
	if len(found) != 1 { return "", fmt.Errorf("se esperaba un único enlace ZIP de Consolidado PO vigente; encontrados: %d", len(found)) }
	for u := range found { return u, nil }
	return "", fmt.Errorf("PO Consolidado no encontrado")
}

func poClient() *http.Client {
	return &http.Client{Timeout: 30*time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via)>=10 || !poOfficial(req.URL) { return fmt.Errorf("redirección no autorizada: %s",req.URL) }; return nil
	}}
}
func poGet(ctx context.Context, client *http.Client, address string) (*http.Response,error) {
	u,e:=url.Parse(address);if e!=nil||!poOfficial(u){return nil,fmt.Errorf("se requiere una URL HTTPS oficial del DTPM")}
	req,e:=http.NewRequestWithContext(ctx,http.MethodGet,address,nil);if e!=nil{return nil,e}
	req.Header.Set("User-Agent","RED-TS Updater")
	resp,e:=client.Do(req);if e!=nil{return nil,e}
	if resp.StatusCode!=http.StatusOK{resp.Body.Close();return nil,fmt.Errorf("DTPM HTTP %d",resp.StatusCode)}
	return resp,nil
}
func discoverPO(ctx context.Context,client *http.Client,log func(string))(string,error){
	var last error
	for _,page:=range []string{poPage,poAlternatePage}{
		if e:=ctx.Err();e!=nil{return "",e}
		log("Consultando "+page)
		resp,e:=poGet(ctx,client,page);if e!=nil{last=e;continue}
		data,e:=io.ReadAll(io.LimitReader(resp.Body,8<<20));resp.Body.Close()
		if e!=nil{if stop:=ctx.Err();stop!=nil{return "",stop};last=e;continue}
		if stop:=ctx.Err();stop!=nil{return "",stop}
		link,e:=findPOZip(resp.Request.URL.String(),string(data));if e==nil{return link,nil};last=e
	}
	return "",fmt.Errorf("no se pudo localizar el PO Consolidado: %w",last)
}
func poCopy(dst io.Writer,src io.Reader,limit int64,log func(string))error{
	buf:=make([]byte,256<<10);var total,next int64;next=32<<20
	for{
		if e:=checkStop();e!=nil{return e}
		n,e:=src.Read(buf)
        if stop:=checkStop();stop!=nil{return stop}
		if n>0{total+=int64(n);if total>limit{return fmt.Errorf("ZIP supera límite de tamaño")};written,w:=dst.Write(buf[:n]);if w!=nil{return w};if written!=n{return io.ErrShortWrite};if stop:=checkStop();stop!=nil{return stop};if log!=nil&&total>=next{log(fmt.Sprintf("Descargados %d MiB",total>>20));next=total+(32<<20)}}
		if e==io.EOF{return nil};if e!=nil{return e}
	}
}
func poDownload(source, dir string, log func(string)) (string, error) {
	archive, _, err := downloadPO(source, dir, log)
	return archive, err
}

func downloadPO(source,dir string,log func(string))(string,string,error){
 return downloadPOWithClient(source,dir,log,poClient())
}
func downloadPOWithClient(source,dir string,log func(string),client *http.Client)(string,string,error){
 if e:=checkStop();e!=nil{return "","",e}
 ctx,cancel:=context.WithCancel(stopRequested.Context());defer cancel()
 if source==""||source==poPage||source==poAlternatePage{var e error;source,e=discoverPO(ctx,client,log);if e!=nil{return "","",e}}
 u,e:=url.Parse(source);if e!=nil||!poOfficial(u)||!strings.EqualFold(path.Ext(u.Path),".zip"){return "","",fmt.Errorf("URL de ZIP oficial inválida")}
 log("Descargando "+source)
 resp,e:=poGet(ctx,client,source);if e!=nil{return "","",e};defer resp.Body.Close()
 if resp.ContentLength>poMaxBytes{return "","",fmt.Errorf("ZIP demasiado grande")}
 p:=filepath.Join(dir,"PO-consolidado.zip")
 f,e:=os.CreateTemp(dir,".redts-download-*.zip");if e!=nil{return "","",e}
 temp:=f.Name();defer os.Remove(temp)
 e=poCopy(f,resp.Body,poMaxBytes,log);closeErr:=f.Close();if e!=nil{return "","",e};if closeErr!=nil{return "","",closeErr}
 if e=checkStop();e!=nil{return "","",e}
 // A canceled/failed download must not be left under the valid cache name.
 if e=os.Rename(temp,p);e!=nil{return "","",e}
 return p,resp.Request.URL.String(),nil
}

func poNumber(s string) string {
	s=strings.TrimSpace(strings.ToUpper(s));s=strings.TrimSpace(strings.TrimPrefix(s,"U"))
	n,e:=strconv.Atoi(s);if e!=nil||n<1||n>99{return ""};return strconv.Itoa(n)
}
func poUnit(name string) string {
	m:=poUnitPattern.FindStringSubmatch(name);if len(m)==0{return ""};return poNumber(m[1])
}
func poAnnex(name string) int {
	m:=poAnnexPattern.FindStringSubmatch(path.Base(name));if len(m)==0{m=poAnnexPattern.FindStringSubmatch(name)};if len(m)==0{return 0};n,_:=strconv.Atoi(m[1]);return n
}
func poExpected(unit string) int {
	n,_:=strconv.Atoi(unit);if n>=2&&n<=5{return 8};return 4
}

// Walk ZIPs without extracting arbitrary member paths to disk. Nested archives
// use generated temporary files, limited in depth and total expanded ZIP size.
func poWalk(archive,prefix,dir string,depth int,budget *int64,visit func(*zip.File,string)error, observe ...func(string))error{
 return poWalkMembers(archive,prefix,dir,depth,budget,map[string]bool{},visit,observe...)
}
func poWalkMembers(archive,prefix,dir string,depth int,budget *int64,seen map[string]bool,visit func(*zip.File,string)error,observe ...func(string))error{
 if depth>4{return fmt.Errorf("ZIP anidado demasiado profundo: %s",prefix)}
 z,e:=zip.OpenReader(archive);if e!=nil{return fmt.Errorf("ZIP %s: %w",prefix,e)};defer z.Close()
 for _,entry:=range z.File{
  if e:=checkStop();e!=nil{return e}
  member,e:=safeZipMember(entry.Name);if e!=nil{return e}
  name:=prefix+member
  for _,f:=range observe{f(name)}
  if entry.FileInfo().IsDir()||strings.HasPrefix(path.Base(name),"~$"){continue}
  ext:=strings.ToLower(path.Ext(name));if ext!=".zip"&&ext!=".xlsx"&&ext!=".xlsm"{continue}
  if entry.Mode()&os.ModeSymlink!=0{return fmt.Errorf("enlace no permitido en ZIP: %s",name)}
  key:=strings.ToLower(name);if seen[key]{return fmt.Errorf("miembro ZIP duplicado: %s",name)};seen[key]=true
  if *budget<0||entry.UncompressedSize64>uint64(*budget){return fmt.Errorf("límite de ZIP/Excel expandido: %s",name)}
  *budget-=int64(entry.UncompressedSize64)
  if ext==".zip"{
   e=func()error{
    f,e:=os.CreateTemp(dir,"nested-*.zip");if e!=nil{return e}
    p:=f.Name();defer os.Remove(p)
    rd,e:=entry.Open();if e!=nil{f.Close();return e}
    e=poCopy(f,rd,int64(entry.UncompressedSize64),nil);rd.Close();ce:=f.Close()
    if e!=nil{return e};if ce!=nil{return ce}
    return poWalkMembers(p,name+"/",dir,depth+1,budget,seen,visit,observe...)
   }()
   if e!=nil{return fmt.Errorf("%s: %w",name,e)}
  }else{
   if entry.UncompressedSize64>512<<20{return fmt.Errorf("Excel demasiado grande: %s",name)}
   if e=visit(entry,name);e!=nil{return e}
  }
 }
 return nil
}
func processPO(source,reference,dest string,output int,overwrite bool,log func(string),only4 ...bool)error{
	dir,e:=os.MkdirTemp("","redts-po-*");if e!=nil{return e};defer os.RemoveAll(dir)
	input,e:=preparePOInput(source,dir,nil,log);if e!=nil{return e}
	return processPOInput(input,reference,dest,dir,output,overwrite,len(only4)>0&&only4[0],log)
}

func processPOInput(input poInput,reference,dest,dir string,output int,overwrite,filter4 bool,log func(string), selection ...map[string]bool)error{
	archive:=input.archive
	if !strings.EqualFold(filepath.Ext(archive),".zip"){return fmt.Errorf("seleccione un ZIP local o URL HTTPS oficial")}
	aPath,_:=filepath.Abs(archive);bPath,_:=filepath.Abs(dest)
	if strings.EqualFold(aPath,bPath){return fmt.Errorf("salida igual al origen")}

	if e:=checkStop();e!=nil{return e}
	var all,embedded,parameters []Departure;var meta AnnexMeta
	metas:=map[string]AnnexMeta{};seen:=map[string]bool{}
 trace:=departureTrace{mode:"PO consolidado DTPM · Anexos 4 y 8",coverage:"Cobertura no confirmada: nómina independiente no disponible",expected:input.expected,references:traceReferenceNames([]string{reference}),sources:map[string]traceSource{}}
 if filter4{trace.mode="PO DTPM · sólo Anexos 4 aplicables"};if len(selection)>0{trace.coverage="Selección parcial explícita; no certifica PO completo"}
 origin:=poTraceOrigin(input)
 budget:=poMaxBytes
	matched:=map[string]bool{}
	declared:=map[string]bool{};for _,u:=range input.expected{declared[u]=true}
	e:=poWalk(archive,"",dir,0,&budget,func(entry *zip.File,name string)error{
		u,a:=poUnit(name),poAnnex(name)
		if len(selection)>0 && (a==4||a==8) {if !selection[0][name]{return nil}}
		if a==4||a==8 {var err error;u,err=annexOnePathUnit(name);if err!=nil{return err}}
		if filter4 && u!="" && poExpected(u)!=4{return nil}
		if filter4 && a==8{return nil}
		if u!=""{seen[u]=true}
		if a!=1&&a!=3&&a!=4&&a!=8{return nil}
		if (a==4||a==8)&&u==""{return fmt.Errorf("no se pudo identificar unidad de %s",name)}
		if a!=1&&a!=3&&a!=poExpected(u){trace.omitted=append(trace.omitted,traceSource{unit:u,archive:origin,member:name,annex:fmt.Sprintf("Anexo %d",a)});log("Omitido (anexo no aplicable): "+name);return nil}
		if len(selection)>0&&(a==4||a==8)&&len(declared)>0&&!declared[u]{return fmt.Errorf("selección fuera de la nómina esperada: U%s (%s)",u,name)}
		if entry.UncompressedSize64>512<<20{return fmt.Errorf("Excel demasiado grande: %s",name)}
		rd,e:=entry.Open();if e!=nil{return e};f,e:=openWorkbookReader(rd);rd.Close();if e!=nil{return fmt.Errorf("%s: %w",name,e)};defer f.Close()
		if e=scanUserCodes(f,func(u,t,v string){if a==3{parameters=append(parameters,Departure{u,t,v})}else{embedded=append(embedded,Departure{u,t,v})}});e!=nil{return fmt.Errorf("%s: %w",name,e)}
		if a==1||a==3{return nil}
		if _,ok:=metas[u];ok{return fmt.Errorf("U%s: más de un anexo %d; no se puede decidir cuál usar",u,a)}
		r,m,x,e:=readDepartures(f,a==4);if e!=nil{return fmt.Errorf("%s: %w",name,e)}
		for i:=range r{if poNumber(r[i][0])!=u{return fmt.Errorf("%s: unidad de fila %q no coincide con U%s",name,r[i][0],u)};r[i][0]=u}
		if len(m.Capacities)==0{return fmt.Errorf("U%s: capacidades no encontradas en %s",u,name)}
		m.Unit=u;metas[u]=m;meta=m;all=append(all,r...);trace.sources[u]=newTraceSource(u,origin,name,fmt.Sprintf("Anexo %d",a),m,len(r),x)
		if len(selection)>0{matched[name]=true}
		log(fmt.Sprintf("U%s | Anexo %d | %d salidas | %d FS excluidos | %s | %s",u,a,len(r),x,name,m.validityNotice))
		return nil
	},input.observeDeclaredUnit(seen));if e!=nil{return e}
	present:=map[string]bool{}
	for u:=range metas{present[u]=true}
	if len(selection)>0 {for name,wanted:=range selection[0]{if wanted&&!matched[name]{return fmt.Errorf("anexo seleccionado ausente o incompatible: %s",name)}}}
	if len(selection)==0 {if e:=checkPOCoverage(input.expected,seen,present,poExpected,func(u string)bool{return !filter4||poExpected(u)==4});e!=nil{return e}} else {log("Selección parcial explícita; no se certifica cobertura del PO completo.")}
	if len(all)==0{return fmt.Errorf("PO Consolidado sin anexos compatibles")}
	if len(selection)==0 && len(input.expected)>0{
 trace.coverage="Cobertura de anexos verificada contra la nómina esperada"
 if filter4{trace.coverage+=" (sólo unidades con Anexo 4; no toda la red)"}
 log("Cobertura de anexos de salidas verificada contra la nómina esperada.")}
	embedded=append(embedded,applicablePOParameters(all,parameters,log)... )
 recovered:=traceRecovered(all);if e:=validateUserCodes(all,embedded,[]string{reference},nil,log);e!=nil{return e};trace.setRecovered(recovered)
	sort.SliceStable(all,func(i,j int)bool{for _,k:=range []int{0,1,4,3,5,8}{if all[i][k]!=all[j][k]{return all[i][k]<all[j][k]}};return false})
	return saveDepartureOutputsWithTrace(all,meta,metas,dest,true,output,overwrite,log,&trace,input.archive,reference)
}
