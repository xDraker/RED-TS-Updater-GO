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

type Departure [9]string
type AnnexMeta struct { Unit, Year, From, To string; Capacities [][]string }
func val(r []string,i int) string { if i<0||i>=len(r) {return ""}; return strings.TrimSpace(r[i]) }
func departureTime(s string)(string,error){
 if n,e:=strconv.ParseFloat(s,64); e==nil && n>=0 && n<1 {return clock(int(math.Min(86399,math.Round(n*86400))),true),nil}
 for _,layout:=range []string{"15:04:05","15:04","3:04:05 PM","3:04 PM"} {if t,e:=time.Parse(layout,strings.ToUpper(s));e==nil{return t.Format("15:04:05"),nil}}
 return "",fmt.Errorf("hora inválida: %q",s)
}
func dayIndex(s string) int {switch strings.ToLower(strings.TrimSpace(s)){case "laboral":return 0;case "sábado","sabado":return 1;case "domingo","domingo y festivos":return 2};return -1}
func slot(d Departure) int {i:=dayIndex(d[4])*4;if d[5]<"05:30:00"{i+=2};if d[3]=="Retorno"{i++};return i}
func headerKey(s string) string {
 s=strings.NewReplacer("á","a","é","e","í","i","ó","o","ú","u","ü","u").Replace(strings.ToLower(s))
 return strings.Map(func(r rune)rune{if r>='a'&&r<='z'||r>='0'&&r<='9'{return r};return -1},s)
}
func annexColumns(r []string) [7]int {
 c:=[7]int{-1,-1,-1,-1,-1,-1,-1}
 for i,v:=range r {switch headerKey(v){
 case "unidad","unidadservicio","unidaddeservicio","unidaddeservicios","unidadservicios","unidadnegocio","unidaddenegocio","us":c[0]=i
 case "codigots","codts","serviciots","codigoserviciots","codigotsservicio":c[1]=i
 case "serviciousuario","codigousuario","codigousuarioservicio","codigodeserviciousuario","codigoserviciousuario":c[2]=i
 case "sentido":c[3]=i
 case "tipodia","tipodedia":c[4]=i
 case "horainicio","horadeinicio","horainicioitinerario","horasalida","horadesalida":c[5]=i
 case "tipobus","tipodebus":c[6]=i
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
 for _,s:=range f.GetSheetList(){
  rr,e:=f.GetRows(s,excelize.Options{RawCellValue:true});if e!=nil{return nil,meta,0,e}
  for h,r:=range rr {if h>24{break}
   cols:=annexColumns(r)
   if convert {if cols[0]<0||cols[1]<0||cols[3]<0||cols[4]<0||cols[5]<0||cols[6]<0{continue}} else {if !strings.EqualFold(val(r,5),"Hora Salida")||!strings.EqualFold(val(r,3),"Sentido"){continue}}
   meta.Unit,_=f.GetCellValue(s,"D2");meta.Year,_=f.GetCellValue(s,"D3");meta.From,_=f.GetCellValue(s,"D4");meta.To,_=f.GetCellValue(s,"D5")
   if convert {if caps,e:=f.GetRows("Diccionario");e==nil {for i,c:=range caps {if headerKey(val(c,1))!="tipologia"||headerKey(val(c,2))!="capacidad"{continue};for _,v:=range caps[i+1:]{n,e:=strconv.Atoi(val(v,2));if e!=nil||n<=0||val(v,1)==""{break};meta.Capacities=append(meta.Capacities,[]string{val(v,1),val(v,2)})};break}}}
   if !convert {for _,name:=range f.GetSheetList(){if headerKey(name)!="capacidades"&&headerKey(name)!="capacidad"&&headerKey(name)!=headerKey("U"+meta.Unit+"_Capacidades"){continue};if caps,e:=f.GetRows(name);e==nil{meta.Capacities=readCapacityTable(caps);if len(meta.Capacities)>0{break}}}}
   var out []Departure;excluded:=0
   for j,r:=range rr[h+1:] {if e:=checkStop();e!=nil{return nil,meta,excluded,e};if val(r,0)==""{continue};var d Departure
    if convert {if strings.EqualFold(val(r,cols[3]),"FS"){excluded++;continue};d=Departure{val(r,cols[0]),val(r,cols[1]),val(r,cols[2]),val(r,cols[3]),val(r,cols[4]),val(r,cols[5]),"","",val(r,cols[6])}} else {for k:=range d{d[k]=val(r,k)}}
    switch strings.ToLower(d[3]){case "ida":d[3]="Ida";case "ret","retorno":d[3]="Retorno";default:return nil,meta,excluded,fmt.Errorf("%s fila %d: sentido inválido %q",s,h+j+2,d[3])}
    day:=dayIndex(d[4]);if day<0{return nil,meta,excluded,fmt.Errorf("tipo día inválido: %s",d[4])};d[4]=[]string{"Laboral","Sábado","Domingo"}[day]
    d[5],e=departureTime(d[5]);if e!=nil{return nil,meta,excluded,e}
    if d[1]==""||d[8]==""{return nil,meta,excluded,fmt.Errorf("%s fila %d incompleta",s,h+j+2)}
    out=append(out,d)
   }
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
 a,_:=filepath.Abs(input);b,_:=filepath.Abs(dest);if strings.EqualFold(a,b){return fmt.Errorf("salida igual al origen")}
 var all []Departure;var embedded []Departure;var meta AnnexMeta; metas:=map[string]AnnexMeta{}
 read:=func(f *excelize.File,name string)error{
 defer f.Close();r,m,x,e:=readDepartures(f,convert);if e!=nil{return fmt.Errorf("%s: %w",name,e)}
 {if e:=scanUserCodes(f,func(u,t,v string){embedded=append(embedded,Departure{u,t,v})});e!=nil{return e}}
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
  metas[u]=um;meta=um;log(fmt.Sprintf("U%s: %d salidas",u,len(rows)))
 }
 all=append(all,r...);log(fmt.Sprintf("%s: %d salidas, %d FS excluidos",name,len(r),x));return nil
}

 if strings.EqualFold(filepath.Ext(input),".zip"){z,e:=zip.OpenReader(input);if e!=nil{return e};defer z.Close();for _,entry:=range z.File{if e:=checkStop();e!=nil{return e};ext:=strings.ToLower(filepath.Ext(entry.Name));if ext!=".xlsx"&&ext!=".xlsm"{continue};if strings.HasPrefix(filepath.Base(entry.Name),"~$"){continue};rd,e:=entry.Open();if e!=nil{return e};f,e:=excelize.OpenReader(rd);rd.Close();if e!=nil{return e};if e=read(f,entry.Name);e!=nil{return e}}}else{f,e:=excelize.OpenFile(input);if e!=nil{return e};if e=read(f,input);e!=nil{return e}}
 if len(all)==0{return fmt.Errorf("sin anexos válidos")}
 n:=len(all);all=append(all,embedded...);if e:=resolveUsers(all,reference,log);e!=nil{return e};all=all[:n]
 if hasMissingUsers(all){
  log("Buscando equivalencias faltantes en Anexos 1 y 3 del PO vigente")
  if e:=recoverOfficialUsers(all,log);e!=nil{return e}
 }
 missing:=userIssues(all);if len(missing)>0{log(fmt.Sprintf("ADVERTENCIA: %d servicios sin equivalencia única; consulte Control códigos",len(missing)))}
 sort.SliceStable(all,func(i,j int)bool{a,b:=all[i],all[j];for _,k:=range []int{0,1,4,3,5,8}{if a[k]!=b[k]{return a[k]<b[k]}};return false})
 return saveDepartureOutputs(all,meta,metas,dest,true,output,overwrite,log)
}
func saveDepartureOutputs(all []Departure,meta AnnexMeta,metas map[string]AnnexMeta,dest string,convert bool,output int,overwrite bool,log func(string))error{
 type job struct{path string;rows []Departure;meta AnnexMeta;multi bool}
 var jobs []job
 if output!=1{jobs=append(jobs,job{dest,all,meta,convert&&len(metas)>1})}
 if output!=0{
  dir:=dest;if output==2{dir=strings.TrimSuffix(dest,filepath.Ext(dest))+" - por unidad"}
  units:=[]string{};grouped:=map[string][]Departure{};for u:=range metas{units=append(units,u)};sort.Strings(units);for _,d:=range all{grouped[d[0]]=append(grouped[d[0]],d)}
  for _,u:=range units{m:=metas[u];safe:=func(s string)string{return strings.Map(func(r rune)rune{if r>='0'&&r<='9'||r=='-'{return r};return -1},s)};name:=fmt.Sprintf("PO %s U%s - Anexo 8.xlsx",safe(m.Year),safe(u));jobs=append(jobs,job{filepath.Join(dir,name),grouped[u],m,false})}
 }
 seen:=map[string]bool{};for _,j:=range jobs{p:=strings.ToLower(filepath.Clean(j.path));if seen[p]{return fmt.Errorf("nombre de salida duplicado: %s",j.path)};seen[p]=true;if st,e:=os.Stat(j.path);e==nil{if st.IsDir()||!overwrite{return fmt.Errorf("destino existente: %s",j.path)}}else if !os.IsNotExist(e){return e}}
 for _,j:=range jobs{
  if e:=checkStop();e!=nil{return e}
  log("Generando "+j.path)
  e:=func()error{f:=excelize.NewFile();defer f.Close();if j.multi{if e:=writeMulti(f,j.rows,metas,log);e!=nil{return e}}else{if e:=writeDepartures(f,j.rows,j.meta,convert);e!=nil{return e}}
  if e:=writeUserControl(f,j.rows);e!=nil{return e};if e:=os.MkdirAll(filepath.Dir(j.path),0755);e!=nil{return e};tmp,e:=os.CreateTemp(filepath.Dir(j.path),"redts-*.xlsx");if e!=nil{return e};name:=tmp.Name();tmp.Close();defer os.Remove(name);if e=f.SaveAs(name);e!=nil{return e};if e:=checkStop();e!=nil{return e};return os.Rename(name,j.path)}()
  if e!=nil{return fmt.Errorf("%s: %w",j.path,e)};log("Guardado: "+j.path)
 }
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
 for i,d:=range all{if e:=checkStop();e!=nil{return e};values:=make([]interface{},9);for j,v:=range d{values[j]=v};t,e:=time.Parse("15:04:05",d[5]);if e!=nil{return e};values[5]=excelize.Cell{StyleID:ts,Value:float64(t.Hour()*3600+t.Minute()*60+t.Second())/86400};if e=sw.SetRow(fmt.Sprintf("A%d",i+8),values);e!=nil{return e}}
 if e=sw.Flush();e!=nil{return e}
 }
 if !convert{return err}
 _,e=f.NewSheet(prefix+"Capacidades");ck(e);put(prefix+"Capacidades",3,1,"Tipo Bus");put(prefix+"Capacidades",4,1,"Capacidad");ck(f.SetCellStyle(prefix+"Capacidades","C1","D1",head));ck(f.SetColWidth(prefix+"Capacidades","C","D",18));for i,c:=range m.Capacities{put(prefix+"Capacidades",3,i+2,c[0]);n,e:=strconv.Atoi(c[1]);if e!=nil{return e};put(prefix+"Capacidades",4,i+2,n);ck(f.SetCellStyle(prefix+"Capacidades",fmt.Sprintf("C%d",i+2),fmt.Sprintf("D%d",i+2),body))}
 groups:=map[string][]Departure{};var keys []string
 for _,d:=range all{if _,ok:=groups[d[1]];!ok{keys=append(keys,d[1])};groups[d[1]]=append(groups[d[1]],d)}
 for _,key:=range keys{if e:=checkStop();e!=nil{return e};rows:=groups[key];users:=map[string]bool{};for _,d:=range rows{if d[2]!=""{users[d[2]]=true}};s:="";if len(users)==1{for v:=range users{s=v}};if s==""{s="TS_"+key};s=prefix+s;if idx,_:=f.GetSheetIndex(s);idx>=0{s=prefix+"TS_"+key};if log!=nil{log("Generando "+s)};_,e=f.NewSheet(s);if e!=nil{return e};for i,v:=range []string{rows[0][0],key,func()string{if len(users)==1{for v:=range users{return v}};return ""}(),m.Year,m.From+" al "+m.To}{put(s,1,i+1,[]string{"UNIDAD DE NEGOCIO","CÓDIGO TS","CÓDIGO USUARIO","AÑO","VIGENCIA"}[i]);put(s,4,i+1,v)}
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

func scanUserCodes(f *excelize.File,add func(string,string,string))error{for _,s:=range f.GetSheetList(){if e:=checkStop();e!=nil{return e};u,_:=f.GetCellValue(s,"D1");ts,_:=f.GetCellValue(s,"D2");usr,_:=f.GetCellValue(s,"D3");a1,_:=f.GetCellValue(s,"A1");a2,_:=f.GetCellValue(s,"A2");a3,_:=f.GetCellValue(s,"A3");if strings.Contains(headerKey(a1),"unidad")&&strings.Contains(headerKey(a2),"ts")&&strings.Contains(headerKey(a3),"usuario"){add(strings.TrimSpace(u),strings.TrimSpace(ts),strings.TrimSpace(usr))};rr,e:=f.GetRows(s,excelize.Options{RawCellValue:true});if e!=nil{return e};for h,r:=range rr{if h>24{break};c:=annexColumns(r);if c[0]<0||c[1]<0||c[2]<0{continue};for _,v:=range rr[h+1:]{add(val(v,c[0]),val(v,c[1]),val(v,c[2]))};break}};return nil}
func userKey(u,t string)string{return strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(u)),"U")+"|"+strings.ToUpper(strings.TrimSpace(t))}
func resolveUsers(rows []Departure, refs []string, log func(string))error{
 codes:=map[string]map[string]bool{}
 add:=func(u,ts,user string){if u==""||ts==""||user==""{return};k:=userKey(u,ts);if codes[k]==nil{codes[k]=map[string]bool{}};codes[k][user]=true}
 for _,d:=range rows{add(d[0],d[1],d[2])}
 read:=func(f *excelize.File)error{defer f.Close();return scanUserCodes(f,add)}
 for _,p:=range refs{if p==""{continue};if strings.EqualFold(filepath.Ext(p),".zip"){
 dir,e:=os.MkdirTemp("","redts-ref-*");if e!=nil{return e}
 budget:=poMaxBytes
 e=poWalk(p,"",dir,0,&budget,func(entry *zip.File,name string)error{
 if entry.UncompressedSize64>512<<20{return fmt.Errorf("Excel demasiado grande: %s",name)}
 rd,e:=entry.Open();if e!=nil{return e};f,e:=excelize.OpenReader(rd);rd.Close();if e!=nil{return e};return read(f)
 });os.RemoveAll(dir);if e!=nil{return e}
 }else{f,e:=excelize.OpenFile(p);if e!=nil{return e};if e=read(f);e!=nil{return e}}}
 missing:=map[string]bool{};filled:=0
 for i,d:=range rows{if d[2]!=""{continue};k:=userKey(d[0],d[1]);if len(codes[k])==1{for v:=range codes[k]{rows[i][2]=v;filled++}}else{missing[k]=true}}
 keys:=make([]string,0,len(missing));for k:=range missing{keys=append(keys,k)};sort.Strings(keys);byUnit:=map[string][]string{};units:=[]string{};for _,k:=range keys{p:=strings.SplitN(k,"|",2);if _,ok:=byUnit[p[0]];!ok{units=append(units,p[0])};byUnit[p[0]]=append(byUnit[p[0]],p[1])};for _,u:=range units{log(fmt.Sprintf("ADVERTENCIA U%s: %d recorridos sin equivalencia: %s",u,len(byUnit[u]),strings.Join(byUnit[u],", ")))}
 log(fmt.Sprintf("Códigos recuperados: %d salidas; recorridos sin equivalencia: %d",filled,len(missing)));return nil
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

func userIssues(rows []Departure) map[string]int {
 counts:=map[string]int{};codes:=map[string]map[string]bool{};blank:=map[string]bool{}
 for _,d:=range rows{k:=userKey(d[0],d[1]);counts[k]++;if d[2]==""{blank[k]=true}else{if codes[k]==nil{codes[k]=map[string]bool{}};codes[k][d[2]]=true}}
 for k:=range counts{if !blank[k]&&len(codes[k])==1{delete(counts,k)}};return counts
}
func writeUserControl(f *excelize.File,rows []Departure)error{
 issues:=userIssues(rows);if len(issues)==0{return nil};s:="Control códigos";if _,e:=f.NewSheet(s);e!=nil{return e}
 if e:=f.SetSheetRow(s,"A1",&[]interface{}{"Unidad","Código TS","Salidas del servicio","Estado"});e!=nil{return e}
 keys:=[]string{};for k:=range issues{keys=append(keys,k)};sort.Strings(keys)
 for i,k:=range keys{p:=strings.SplitN(k,"|",2);if e:=f.SetSheetRow(s,fmt.Sprintf("A%d",i+2),&[]interface{}{p[0],p[1],issues[k],"Sin equivalencia única"});e!=nil{return e}}
 return f.SetColWidth(s,"A","D",26)
}

func hasMissingUsers(rows []Departure)bool{for _,d:=range rows{if strings.TrimSpace(d[2])==""{return true}};return false}
func recoverOfficialUsers(rows []Departure,log func(string))error{
 dir,e:=os.MkdirTemp("","redts-codes-*");if e!=nil{return e};defer os.RemoveAll(dir)
 archive,e:=poDownload("",dir,log);if e!=nil{return e}
 return recoverArchiveUsers(rows,archive,dir,log)
}
func recoverArchiveUsers(rows []Departure,archive,dir string,log func(string))error{
 var refs []Departure;budget:=poMaxBytes
 e:=poWalk(archive,"",dir,0,&budget,func(entry *zip.File,name string)error{
 a:=poAnnex(name);if a!=1&&a!=3{return nil}
 if entry.UncompressedSize64>512<<20{return fmt.Errorf("Excel demasiado grande: %s",name)}
 rd,e:=entry.Open();if e!=nil{return e};f,e:=excelize.OpenReader(rd);rd.Close();if e!=nil{return e};defer f.Close()
 return scanUserCodes(f,func(u,t,v string){refs=append(refs,Departure{u,t,v})})
 });if e!=nil{return e}
 n:=len(rows);combined:=append(append([]Departure(nil),rows...),refs...)
 if e=resolveUsers(combined,nil,log);e!=nil{return e};copy(rows,combined[:n]);return nil
}
