package main

import (
 "archive/zip"
 "fmt"
 "math"
 "os"
 "path/filepath"
 "sort"
 "strconv"
 "strings"
 "time"
 "github.com/xuri/excelize/v2"
)

const departureColumns = 9
const injectionPoint = departureColumns

type Departure [departureColumns + 1]string
type AnnexMeta struct { Unit, Year, From, To string; Capacities [][]string; validityNotice string }
func val(r []string,i int) string { if i<0||i>=len(r) {return ""}; return strings.TrimSpace(r[i]) }
func departureTime(s string)(string,error){
 t,e:=parseClock(s); if e!=nil{return "",e}; return clock(t,true),nil
}
func dayIndex(s string) int {switch strings.ToLower(strings.TrimSpace(s)){case "laboral":return 0;case "sábado","sabado":return 1;case "domingo","domingo y festivos":return 2};return -1}
func slot(d Departure) int {i:=dayIndex(d[4])*4;if d[5]<"05:30:00"{i+=2};if d[3]=="Retorno"{i++};return i}
func headerKey(s string) string {
 s=strings.NewReplacer("á","a","é","e","í","i","ó","o","ú","u","ü","u").Replace(strings.ToLower(s))
 return strings.Map(func(r rune)rune{if r>='a'&&r<='z'||r>='0'&&r<='9'{return r};return -1},s)
}
func annexColumns(r []string) [8]int {
 c:=[8]int{-1,-1,-1,-1,-1,-1,-1,-1}
 for i,v:=range r {switch headerKey(v){
 case "unidad","unidadservicio","unidaddeservicio","unidaddeservicios","unidadservicios","unidadnegocio","unidaddenegocio","us":c[0]=i
 case "codigots","codts","serviciots","codigoserviciots","codigotsservicio":c[1]=i
 case "serviciousuario","codigousuario","codigousuarioservicio","codigodeserviciousuario","codigoserviciousuario":c[2]=i
 case "sentido":c[3]=i
 case "tipodia","tipodedia":c[4]=i
 case "horainicio","horadeinicio","horainicioitinerario","horasalida","horadesalida":c[5]=i
 case "tipobus","tipodebus":c[6]=i
 case "puntoinicio","puntodeinicio":c[7]=i
 }}
 return c
}
func readCapacityTable(rr [][]string) [][]string {
 for i,r:=range rr {bus,cap:=-1,-1;for j,v:=range r{switch headerKey(v){case "tipobus","tipodebus","tipologia":bus=j;case "capacidad","capacidadbus","capacidaddebus":cap=j}}
 if bus<0||cap<0{continue};var out [][]string
 for _,v:=range rr[i+1:]{n,e:=strconv.ParseFloat(val(v,cap),64);if e==nil&&n>0&&n<=10000&&n==math.Trunc(n)&&val(v,bus)!=""{out=append(out,[]string{val(v,bus),strconv.Itoa(int(n))})}}
 if len(out)>0{return out}
 };return nil
}
func readDepartures(f *excelize.File,convert bool)([]Departure,AnnexMeta,int,error){
 var meta AnnexMeta
 var original annex8Table;var converted annex4Table;var e error
 if convert{converted,e=findAnnex4Table(f)}else{original,e=findAnnex8Table(f)}
 if e!=nil{return nil,meta,0,e}
 for _,s:=range f.GetSheetList(){
  if convert&&s!=converted.sheet||!convert&&s!=original.sheet{continue}
  rr,e:=f.GetRows(s,excelize.Options{RawCellValue:true});if e!=nil{return nil,meta,0,e}
  for h:=range rr {if h>24{break}
   cols:=converted.columns
   if convert&&h!=converted.row||!convert&&h!=original.row{continue}
   meta.Unit,_=f.GetCellValue(s,"D2");meta.Year,_=f.GetCellValue(s,"D3");meta.From,_=f.GetCellValue(s,"D4");meta.To,_=f.GetCellValue(s,"D5")
   meta.validityNotice,e=publishedValidity(f,s);if e!=nil{return nil,meta,0,e}
   if convert {if caps,e:=f.GetRows("Diccionario");e==nil {for i,c:=range caps {if headerKey(val(c,1))!="tipologia"||headerKey(val(c,2))!="capacidad"{continue};for _,v:=range caps[i+1:]{n,e:=strconv.Atoi(val(v,2));if e!=nil||n<=0||val(v,1)==""{break};meta.Capacities=append(meta.Capacities,[]string{val(v,1),val(v,2)})};break}}}
   if !convert {for _,name:=range f.GetSheetList(){if headerKey(name)!="capacidades"&&headerKey(name)!="capacidad"&&headerKey(name)!=headerKey("U"+meta.Unit+"_Capacidades"){continue};if caps,e:=f.GetRows(name);e==nil{meta.Capacities=readCapacityTable(caps);if len(meta.Capacities)>0{break}}}}
   var out []Departure;excluded:=0
   var points map[int][]string
   if !convert && s=="Salidas" {points,e=readInjectionPoints(f);if e!=nil{return nil,meta,excluded,e}}
   for j,r:=range rr[h+1:] {if e:=checkStop();e!=nil{return nil,meta,excluded,e};mapped:=original.columns[:];if convert{mapped=cols[:]};unitColumn:=mapped[0];if val(r,unitColumn)==""{
    for _,c:=range mapped[1:]{if val(r,c)!=""{return nil,meta,excluded,sourceCellError(s,unitColumn+1,h+j+2,fmt.Errorf("registro incompleto: unidad vacía"))}}
    continue
   };var d Departure
    if convert {if strings.EqualFold(val(r,cols[3]),"FS"){excluded++;continue};d=Departure{val(r,cols[0]),val(r,cols[1]),val(r,cols[2]),val(r,cols[3]),val(r,cols[4]),val(r,cols[5]),"","",val(r,cols[6])};if injected(d){d[injectionPoint]=val(r,cols[7])}} else {for k,c:=range original.columns{d[k]=val(r,c)}}
    switch strings.ToLower(d[3]){case "ida":d[3]="Ida";case "ret","retorno":d[3]="Retorno";default:return nil,meta,excluded,fmt.Errorf("%s fila %d: sentido inválido %q",s,h+j+2,d[3])}
    day:=dayIndex(d[4]);if day<0{dayColumn:=original.columns[4]+1;if convert{dayColumn=cols[4]+1};return nil,meta,excluded,sourceCellError(s,dayColumn,h+j+2,fmt.Errorf("tipo día inválido: %s",d[4]))};d[4]=[]string{"Laboral","Sábado","Domingo"}[day]
    d[5],e=departureTime(d[5]);if e!=nil{hourColumn:=original.columns[5]+1;if convert{hourColumn=cols[5]+1};return nil,meta,excluded,sourceCellError(s,hourColumn,h+j+2,e)}
    if d[1]==""||d[8]==""{return nil,meta,excluded,fmt.Errorf("%s fila %d incompleta",s,h+j+2)}
    if saved,ok:=points[h+j+2];ok{if e=restoreInjectionPoint(&d,saved);e!=nil{return nil,meta,excluded,e};delete(points,h+j+2)}
    out=append(out,d)
   }
   if len(points)!=0{return nil,meta,excluded,fmt.Errorf("hay puntos de inicio sin fila correspondiente en Salidas")}
   if len(out)==0{return nil,meta,excluded,fmt.Errorf("sin salidas")}
   return out,meta,excluded,nil
  }
 }
 return nil,meta,0,fmt.Errorf("encabezado de Anexo no encontrado; se requiere hoja tabular")
}
func processDepartures(input,dest string,convert bool,log func(string),reference ...string)error{
 return processDepartureOutput(input,dest,convert,0,true,log,reference...)
}
func processDepartureOutput(input,dest string,convert bool,output int,overwrite bool,log func(string),reference ...string)error{
 return processDepartureOutputWithInputs(input,dest,convert,output,overwrite,log,nil,reference...)
}
func processDepartureOutputWithInputs(input,dest string,convert bool,output int,overwrite bool,log func(string),extraInputs []string,reference ...string)error{
 return processDepartureOutputTraced(input,dest,convert,output,overwrite,log,extraInputs,nil,"",reference...)
}
func processDepartureOutputTraced(input,dest string,convert bool,output int,overwrite bool,log func(string),extraInputs []string,aliases map[string]traceSource,localRoot string,reference ...string)error{
 a,_:=filepath.Abs(input);b,_:=filepath.Abs(dest);if strings.EqualFold(a,b){return fmt.Errorf("salida igual al origen")}
 var all []Departure;var embedded []Departure;var meta AnnexMeta; metas:=map[string]AnnexMeta{}
 kind:="Anexo 8 original";if convert{kind="Anexo 4 → 8"}
 trace:=departureTrace{mode:kind,coverage:"Archivos seleccionados; no certifica el PO completo",references:traceReferenceNames(reference),sources:map[string]traceSource{}}
 if aliases!=nil{trace.mode="Anexos 8 seleccionados (PO y archivos locales)"}
 read:=func(f *excelize.File,name string,archiveMember ...bool)error{
 defer f.Close();r,m,x,e:=readDepartures(f,convert);if e!=nil{return fmt.Errorf("%s: %w",name,e)}
 {if e:=scanUserCodes(f,func(u,t,v string){embedded=append(embedded,Departure{u,t,v})});e!=nil{return e}}
 if len(archiveMember)>0 && archiveMember[0] {
  u,e:=annexOnePathUnit(name);if e!=nil{return e};if u!=""{for _,d:=range r{if poNumber(d[0])!=u{return fmt.Errorf("%s: unidad de fila %q no coincide con U%s de la ruta",name,d[0],u)}}}
 }
 grouped:=map[string][]Departure{};for _,d:=range r{grouped[d[0]]=append(grouped[d[0]],d)}
 for u,rows:=range grouped{
  if _,ok:=metas[u];ok{return fmt.Errorf("unidad repetida U%s en %s; evite mezclar anexos de la misma unidad",u,name)}
  um:=m;um.Unit=u
  if convert{if len(grouped)!=1||(m.Unit!=""&&m.Unit!=u){return fmt.Errorf("unidad inconsistente: %s",name)}}else if len(grouped)>1{
   um=AnnexMeta{Unit:u};caps,e:=f.GetRows("U"+u+"_Capacidades");if e!=nil{return fmt.Errorf("U%s: faltan capacidades en %s",u,name)}
   um.Capacities=readCapacityTable(caps)
   for _,s:=range f.GetSheetList(){if !strings.HasPrefix(s,"U"+u+"_")||s=="U"+u+"_Capacidades"{continue};um.Year,_=f.GetCellValue(s,"D4");vig,_:=f.GetCellValue(s,"D5");p:=strings.SplitN(vig," al ",2);if len(p)==2{um.From=p[0];um.To=p[1]};break}
  }
  if len(um.Capacities)==0{return fmt.Errorf("U%s: capacidades no encontradas en %s",u,name)}
  metas[u]=um;meta=um
  root,member:=traceFilename(input),"";if len(archiveMember)>0&&archiveMember[0]{member=name}
  if aliases!=nil{if alias,ok:=aliases[name];ok{root,member=alias.archive,alias.member}else if strings.HasPrefix(name,"local/"){parts:=strings.SplitN(name,"/",3);if len(parts)==3{root,member=traceFilename(localRoot),parts[2]}}}
  trace.sources[u]=newTraceSource(u,root,member,kind,um,len(rows),x)
  log(fmt.Sprintf("U%s: %d salidas",u,len(rows)))
 }
 all=append(all,r...);log(fmt.Sprintf("%s: %d salidas, %d FS excluidos | %s",name,len(r),x,m.validityNotice));return nil
}

 if strings.EqualFold(filepath.Ext(input),".zip"){
  if e:=walkManualExcelZIP(input,func(entry *zip.File,name string)error{
   rd,e:=entry.Open();if e!=nil{return fmt.Errorf("%s: %w",name,e)}
   f,e:=excelize.OpenReader(rd);rd.Close();if e!=nil{return fmt.Errorf("%s: %w",name,e)}
   return read(f,name,true)
  });e!=nil{return e}
 }else{f,e:=excelize.OpenFile(input);if e!=nil{return e};if e=read(f,input);e!=nil{return e}}
 if len(all)==0{return fmt.Errorf("sin anexos válidos")}
 recovered:=traceRecovered(all);if e:=validateUserCodes(all,embedded,reference,recoverOfficialUsers,log);e!=nil{return e};trace.setRecovered(recovered)
 sort.SliceStable(all,func(i,j int)bool{a,b:=all[i],all[j];for _,k:=range []int{0,1,4,3,5,8}{if a[k]!=b[k]{return a[k]<b[k]}};return false})
 return saveDepartureOutputsWithTrace(all,meta,metas,dest,true,output,overwrite,log,&trace,append(append([]string{input},reference...),extraInputs...)...)
}
func saveDepartureOutputs(all []Departure,meta AnnexMeta,metas map[string]AnnexMeta,dest string,convert bool,output int,overwrite bool,log func(string),inputs ...string)error{
 return saveDepartureOutputsWithTrace(all,meta,metas,dest,convert,output,overwrite,log,nil,inputs...)
}
func saveDepartureOutputsWithTrace(all []Departure,meta AnnexMeta,metas map[string]AnnexMeta,dest string,convert bool,output int,overwrite bool,log func(string),trace *departureTrace,inputs ...string)error{
 type job struct{path string;rows []Departure;meta AnnexMeta;multi bool}
 var jobs []job
 if output!=1{jobs=append(jobs,job{dest,all,meta,convert&&len(metas)>1})}
 if output!=0{
  dir:=dest;if output==2{dir=strings.TrimSuffix(dest,filepath.Ext(dest))+" - por unidad"}
  units:=[]string{};grouped:=map[string][]Departure{};for u:=range metas{units=append(units,u)};sort.Strings(units);for _,d:=range all{grouped[d[0]]=append(grouped[d[0]],d)}
  for _,u:=range units{m:=metas[u];safe:=func(s string)string{return strings.Map(func(r rune)rune{if r>='0'&&r<='9'||r=='-'{return r};return -1},s)};name:=fmt.Sprintf("PO %s U%s - Anexo 8.xlsx",safe(m.Year),safe(u));jobs=append(jobs,job{filepath.Join(dir,name),grouped[u],m,false})}
 }
 staged:=make([]stagedExport,0,len(jobs))
 defer func(){for _,j:=range staged{if j.stage!=""{os.Remove(j.stage)}}}()
 seen:=map[string]bool{}
 for _,j:=range jobs{
  p:=strings.ToLower(filepath.Clean(j.path));if seen[p]{return fmt.Errorf("nombre de salida duplicado: %s",j.path)};seen[p]=true
  item,e:=prepareExport(j.path,overwrite,inputs...);if e!=nil{return e};staged=append(staged,item)
 }
 for i,j:=range jobs{
  log("Generando "+j.path)
  name,e:=stageExport(j.path,func(p string)error{
   f:=excelize.NewFile();defer f.Close()
   if j.multi{if e:=writeMulti(f,j.rows,metas,log);e!=nil{return e}}else{if e:=writeDepartures(f,j.rows,j.meta,convert);e!=nil{return e}}
   var report [][]string
   if trace!=nil{scope:="Consolidado";if j.path!=dest||output==1{scope="Por unidad"};report=departureTraceRows(*trace,j.rows,scope);if e:=writeDepartureTrace(f,report);e!=nil{return e}}
   return saveCheckedWorkbook(f,p,func(reopened *excelize.File)error{return validateDepartureWorkbook(reopened,j.rows,j.meta,metas,convert,j.multi,report)})
  })
  if e!=nil{return fmt.Errorf("%s: %w",j.path,e)}
  staged[i].stage=name
 }
 if e:=publishExports(staged);e!=nil{return e}
 for _,j:=range jobs{log("Guardado: "+j.path)}
 log(fmt.Sprintf("Total: %d salidas, %d archivos",len(all),len(jobs)));return nil
}

func writeDepartures(f *excelize.File,all []Departure,m AnnexMeta,convert bool)error{
 return writeDepartureSheets(f,all,m,convert,true,"",nil)
}
func writeDepartureSheets(f *excelize.File,all []Departure,m AnnexMeta,convert,summary bool,prefix string,log func(string))error{
 var err error
 ck:=func(e error){if err==nil&&e!=nil{err=e}}
 put:=func(s string,c,r int,v interface{}){a,_:=excelize.CoordinatesToCellName(c,r);ck(f.SetCellValue(s,a,v))}
 style:=func(bg string,bold bool,num int)int{id,e:=f.NewStyle(&excelize.Style{Font:&excelize.Font{Family:"Arial",Size:10,Bold:bold,Color:func()string{if bg=="C00000"{return "FFFFFF"};return "000000"}()},Fill:excelize.Fill{Type:"pattern",Pattern:1,Color:[]string{bg}},Alignment:&excelize.Alignment{Horizontal:"center",Vertical:"center"},Border:[]excelize.Border{{Type:"left",Color:"000000",Style:1},{Type:"right",Color:"000000",Style:1},{Type:"top",Color:"000000",Style:1},{Type:"bottom",Color:"000000",Style:1}},NumFmt:num});ck(e);return id}
 head:=style("C00000",false,0);body:=style("FFFFFF",false,0);night:=body;green:=style("92D050",false,0);fmtTime:="hh:mm:ss";ts,e:=f.NewStyle(&excelize.Style{CustomNumFmt:&fmtTime,Alignment:&excelize.Alignment{Horizontal:"center"},Border:[]excelize.Border{{Type:"left",Color:"000000",Style:1},{Type:"right",Color:"000000",Style:1},{Type:"top",Color:"000000",Style:1},{Type:"bottom",Color:"000000",Style:1}}});ck(e)
 if summary {
 if len(all)>1048569{return fmt.Errorf("Salidas supera el límite de filas Excel")}
 if e:=f.SetSheetName("Sheet1","Salidas");e!=nil{return e}
 s:="Salidas";sw,e:=f.NewStreamWriter(s);if e!=nil{return e}
 if e=sw.SetColWidth(1,9,19);e!=nil{return e}
 if e=sw.SetPanes(&excelize.Panes{Freeze:true,YSplit:7,TopLeftCell:"A8",ActivePane:"bottomLeft"});e!=nil{return e}
 if e=sw.SetRow("A1",[]interface{}{excelize.Cell{StyleID:head,Value:"ANEXO-PO N° 8: ITINERARIOS"}});e!=nil{return e}
 if convert{for i,v:=range []string{m.Unit,m.Year,m.From,m.To}{if e=sw.SetRow(fmt.Sprintf("A%d",i+2),[]interface{}{excelize.Cell{StyleID:head,Value:[]string{"UNIDAD DE SERVICIO","AÑO","FECHA INICIO","FECHA TÉRMINO"}[i]},excelize.Cell{StyleID:head},excelize.Cell{StyleID:head},excelize.Cell{StyleID:func()int{if i==2{return green};return body}(),Value:v}});e!=nil{return e}}}
 headers:=[]interface{}{};for _,v:=range []string{"Unidad","Codigo TS","Codigo Usuario","Sentido","Tipo Dia","Hora Salida","MH","Periodo","Tipo Bus"}{headers=append(headers,excelize.Cell{StyleID:head,Value:v})}
 if e=sw.SetRow("A7",headers);e!=nil{return e}
 for i,d:=range all{if e:=checkStop();e!=nil{return e};values:=make([]interface{},departureColumns);for j,v:=range d[:departureColumns]{values[j]=v};t,e:=time.Parse("15:04:05",d[5]);if e!=nil{return e};values[5]=excelize.Cell{StyleID:ts,Value:float64(t.Hour()*3600+t.Minute()*60+t.Second())/86400};if e=sw.SetRow(fmt.Sprintf("A%d",i+8),values);e!=nil{return e}}
 if e=sw.Flush();e!=nil{return e}
 if e=writeInjectionPoints(f,all);e!=nil{return e}
 }
 if !convert{return err}
 _,e=f.NewSheet(prefix+"Capacidades");ck(e);put(prefix+"Capacidades",3,1,"Tipo Bus");put(prefix+"Capacidades",4,1,"Capacidad");ck(f.SetCellStyle(prefix+"Capacidades","C1","D1",head));ck(f.SetColWidth(prefix+"Capacidades","C","D",18));for i,c:=range m.Capacities{put(prefix+"Capacidades",3,i+2,c[0]);n,e:=strconv.Atoi(c[1]);if e!=nil{return e};put(prefix+"Capacidades",4,i+2,n);ck(f.SetCellStyle(prefix+"Capacidades",fmt.Sprintf("C%d",i+2),fmt.Sprintf("D%d",i+2),body))}
 groups:=map[string][]Departure{};var keys []string
 for _,d:=range all{if _,ok:=groups[d[1]];!ok{keys=append(keys,d[1])};groups[d[1]]=append(groups[d[1]],d)}
 for _,key:=range keys{if e:=checkStop();e!=nil{return e};rows:=groups[key];users:=map[string]string{};for _,d:=range rows{putUserCode(users,d[2])};s:="";if len(users)==1{for _,v:=range users{s=v}};if s==""{s="TS_"+key};s=prefix+s;if idx,_:=f.GetSheetIndex(s);idx>=0{s=prefix+"TS_"+key};if log!=nil{log("Generando "+s)};_,e=f.NewSheet(s);if e!=nil{return e};for i,v:=range []string{rows[0][0],key,func()string{if len(users)==1{for _,v:=range users{return v}};return ""}(),m.Year,m.From+" al "+m.To}{put(s,1,i+1,[]string{"UNIDAD DE NEGOCIO","CÓDIGO TS","CÓDIGO USUARIO","AÑO","VIGENCIA"}[i]);put(s,4,i+1,v)}
 ck(f.SetCellStyle(s,"D5","F5",green));ck(f.MergeCell(s,"D5","F5"));put(s,1,6,"Hora de Salida");put(s,1,7,"Dia Tipo");put(s,1,8,"Servicio");put(s,1,9,"No Salida")
 var blocks [12][]Departure;max:=0
 for _,d:=range rows{b:=slot(d);blocks[b]=append(blocks[b],d);if len(blocks[b])>max{max=len(blocks[b])}}
 for b:=0;b<6;b++{c:=2+b*4;put(s,c,7,[]string{"Laboral","Sábado","Domingo y Festivos"}[b/2]);put(s,c,8,[]string{"Diurno","Nocturno"}[b%2]);for r:=7;r<=8;r++{a,_:=excelize.CoordinatesToCellName(c,r);z,_:=excelize.CoordinatesToCellName(c+3,r);ck(f.MergeCell(s,a,z))};for j,v:=range []string{"IDA","TB","RET","TB"}{put(s,c+j,9,v)}}
 ck(f.SetCellStyle(s,"A7","Y9",head));ck(f.SetColWidth(s,"A","A",23));ck(f.SetColWidth(s,"B","Y",13))
 for i:=0;i<max;i++{if e:=checkStop();e!=nil{return e};put(s,1,i+10,i+1);for b:=0;b<12;b++{c:=2+b*2;a,_:=excelize.CoordinatesToCellName(c,i+10);z,_:=excelize.CoordinatesToCellName(c+1,i+10);st:=body;if b%4>=2{st=night};ck(f.SetCellStyle(s,a,z,st));if i<len(blocks[b]){d:=blocks[b][i];t,_:=time.Parse("15:04:05",d[5]);put(s,c,i+10,float64(t.Hour()*3600+t.Minute()*60+t.Second())/86400);ck(f.SetCellStyle(s,a,a,ts));put(s,c+1,i+10,d[8])}}}
 ck(f.SetPanes(s,&excelize.Panes{Freeze:true,YSplit:9,TopLeftCell:"A10",ActivePane:"bottomLeft"}))
 }
 return err
}

func scanUserCodes(f *excelize.File, add func(string, string, string)) error {
 for _, s := range f.GetSheetList() {
  if e:=checkStop(); e!=nil{return e}
  u,_:=f.GetCellValue(s,"D1"); ts,_:=f.GetCellValue(s,"D2"); usr,_:=f.GetCellValue(s,"D3")
  a1,_:=f.GetCellValue(s,"A1"); a2,_:=f.GetCellValue(s,"A2"); a3,_:=f.GetCellValue(s,"A3")
  if strings.Contains(headerKey(a1),"unidad")&&strings.Contains(headerKey(a2),"ts")&&strings.Contains(headerKey(a3),"usuario"){add(strings.TrimSpace(u),strings.TrimSpace(ts),strings.TrimSpace(usr))}
  rr,e:=f.GetRows(s,excelize.Options{RawCellValue:true}); if e!=nil{return e}
  for h,r:=range rr{
   if h>24{break}
   c:=annexColumns(r);if c[0]<0||c[1]<0||c[2]<0{continue}
   status:=-1
   for i,v:=range r{if headerKey(v)=="estadodelservicio"{status=i;break}}
   for _,v:=range rr[h+1:]{
    if strings.EqualFold(val(v,status),"Eliminado"){continue}
    add(val(v,c[0]),val(v,c[1]),val(v,c[2]))
   }
   break
  }
 }
 return nil
}
func writeMulti(f *excelize.File,all []Departure,metas map[string]AnnexMeta,log func(string))error{
 if e:=writeDepartures(f,all,AnnexMeta{},false);e!=nil{return e}
 units:=[]string{};for u:=range metas{units=append(units,u)};sort.Strings(units)
 grouped:=map[string][]Departure{};for _,d:=range all{grouped[d[0]]=append(grouped[d[0]],d)}
 for _,u:=range units{
  log(fmt.Sprintf("Generando U%s: %d salidas",u,len(grouped[u])))
  if e:=writeDepartureSheets(f,grouped[u],metas[u],true,false,"U"+u+"_",log);e!=nil{return fmt.Errorf("U%s: %w",u,e)}
 }
 return nil
}
