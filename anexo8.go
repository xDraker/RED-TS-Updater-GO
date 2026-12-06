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
 case "unidad","unidadservicio","unidaddeservicio","unidadnegocio","unidaddenegocio","us":c[0]=i
 case "codigots","codts","serviciots","codigoserviciots","codigotsservicio":c[1]=i
 case "serviciousuario","codigousuario","codigousuarioservicio","codigodeserviciousuario","codigoserviciousuario":c[2]=i
 case "sentido":c[3]=i
 case "tipodia","tipodedia":c[4]=i
 case "horainicio","horadeinicio","horainicioitinerario","horasalida","horadesalida":c[5]=i
 case "tipobus","tipodebus":c[6]=i
 }}
 return c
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
   var out []Departure;excluded:=0
   for j,r:=range rr[h+1:] {if val(r,0)==""{continue};var d Departure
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
 a,_:=filepath.Abs(input);b,_:=filepath.Abs(dest);if strings.EqualFold(a,b){return fmt.Errorf("salida igual al origen")}
 var all []Departure;var meta AnnexMeta; metas:=map[string]AnnexMeta{}
 read:=func(f *excelize.File,name string)error{defer f.Close();r,m,x,e:=readDepartures(f,convert);if e!=nil{return fmt.Errorf("%s: %w",name,e)};if convert {if m.Unit==""{m.Unit=r[0][0]};for _,d:=range r{if d[0]!=m.Unit{return fmt.Errorf("unidad inconsistente: %s",name)}};if _,ok:=metas[m.Unit];ok{return fmt.Errorf("unidad repetida en ZIP: %s",m.Unit)};metas[m.Unit]=m};meta=m;all=append(all,r...);log(fmt.Sprintf("%s: %d salidas, %d FS excluidos",name,len(r),x));return nil}
 if strings.EqualFold(filepath.Ext(input),".zip"){z,e:=zip.OpenReader(input);if e!=nil{return e};defer z.Close();for _,entry:=range z.File{ext:=strings.ToLower(filepath.Ext(entry.Name));if ext!=".xlsx"&&ext!=".xlsm"{continue};if strings.HasPrefix(filepath.Base(entry.Name),"~$"){continue};rd,e:=entry.Open();if e!=nil{return e};f,e:=excelize.OpenReader(rd);rd.Close();if e!=nil{return e};if e=read(f,entry.Name);e!=nil{return e}}}else{f,e:=excelize.OpenFile(input);if e!=nil{return e};if e=read(f,input);e!=nil{return e}}
 if len(all)==0{return fmt.Errorf("sin anexos válidos")}
 if convert {if e:=resolveUsers(all,reference,log);e!=nil{return e}}
 sort.SliceStable(all,func(i,j int)bool{a,b:=all[i],all[j];for _,k:=range []int{0,1,4,3,5,8}{if a[k]!=b[k]{return a[k]<b[k]}};return false})
 f:=excelize.NewFile();defer f.Close()
 if convert&&len(metas)>1 {if e:=writeMulti(f,all,metas);e!=nil{return e}} else {if e:=writeDepartures(f,all,meta,convert);e!=nil{return e}}
 if e:=os.MkdirAll(filepath.Dir(dest),0755);e!=nil{return e};tmp,e:=os.CreateTemp(filepath.Dir(dest),"redts-*.xlsx");if e!=nil{return e};name:=tmp.Name();tmp.Close();defer os.Remove(name);if e=f.SaveAs(name);e!=nil{return e};if e=os.Rename(name,dest);e!=nil{return e};log(fmt.Sprintf("Total: %d salidas",len(all)));return nil
}
func writeDepartures(f *excelize.File,all []Departure,m AnnexMeta,convert bool)error{
 var err error
 ck:=func(e error){if err==nil&&e!=nil{err=e}}
 put:=func(s string,c,r int,v interface{}){a,_:=excelize.CoordinatesToCellName(c,r);ck(f.SetCellValue(s,a,v))}
 style:=func(bg string,bold bool,num int)int{id,e:=f.NewStyle(&excelize.Style{Font:&excelize.Font{Family:"Arial",Size:10,Bold:bold},Fill:excelize.Fill{Type:"pattern",Pattern:1,Color:[]string{bg}},Alignment:&excelize.Alignment{Horizontal:"center",Vertical:"center"},Border:[]excelize.Border{{Type:"left",Color:"000000",Style:1},{Type:"right",Color:"000000",Style:1},{Type:"top",Color:"000000",Style:1},{Type:"bottom",Color:"000000",Style:1}},NumFmt:num});ck(e);return id}
 head:=style("D9E1F2",true,0);body:=style("FFFFFF",false,0);night:=style("E7E6E6",false,0);fmtTime:="hh:mm:ss";ts,e:=f.NewStyle(&excelize.Style{CustomNumFmt:&fmtTime,Alignment:&excelize.Alignment{Horizontal:"center"},Border:[]excelize.Border{{Type:"left",Color:"000000",Style:1},{Type:"right",Color:"000000",Style:1},{Type:"top",Color:"000000",Style:1},{Type:"bottom",Color:"000000",Style:1}}});ck(e)
 ck(f.SetSheetName("Sheet1","Salidas"));s:="Salidas";put(s,1,1,"ANEXO-PO N° 8: ITINERARIOS");if convert{for i,v:=range []string{m.Unit,m.Year,m.From,m.To}{put(s,1,i+2,[]string{"UNIDAD DE SERVICIO","AÑO","FECHA INICIO","FECHA TÉRMINO"}[i]);put(s,4,i+2,v)}}
 for i,v:=range []string{"Unidad","Codigo TS","Codigo Usuario","Sentido","Tipo Dia","Hora Salida","MH","Periodo","Tipo Bus"}{put(s,i+1,7,v)}
 ck(f.SetCellStyle(s,"A7","I7",head));ck(f.SetColWidth(s,"A","I",19));ck(f.SetPanes(s,&excelize.Panes{Freeze:true,YSplit:7,TopLeftCell:"A8",ActivePane:"bottomLeft"}))
 for i,d:=range all{for j,v:=range d{put(s,j+1,i+8,v)}};ck(f.AutoFilter(s,fmt.Sprintf("A7:I%d",len(all)+7),nil))
 if !convert{return err}
 _,e=f.NewSheet("Capacidades");ck(e);put("Capacidades",3,1,"Tipo Bus");put("Capacidades",4,1,"Capacidad");for i,c:=range m.Capacities{put("Capacidades",3,i+2,c[0]);put("Capacidades",4,i+2,c[1])}
 groups:=map[string][]Departure{};var keys []string
 for _,d:=range all{if _,ok:=groups[d[1]];!ok{keys=append(keys,d[1])};groups[d[1]]=append(groups[d[1]],d)}
 for _,key:=range keys{rows:=groups[key];s:=rows[0][2];if s==""{s="TS_"+key};if idx,_:=f.GetSheetIndex(s);idx>=0{s="TS_"+key};_,e=f.NewSheet(s);if e!=nil{return e};for i,v:=range []string{rows[0][0],key,rows[0][2],m.Year,m.From+" al "+m.To}{put(s,1,i+1,[]string{"UNIDAD DE NEGOCIO","CÓDIGO TS","CÓDIGO USUARIO","AÑO","VIGENCIA"}[i]);put(s,4,i+1,v)}
 put(s,1,6,"Hora de Salida");put(s,1,7,"Dia Tipo");put(s,1,8,"Servicio");put(s,1,9,"No Salida")
 var blocks [12][]Departure;max:=0
 for _,d:=range rows{b:=slot(d);blocks[b]=append(blocks[b],d);if len(blocks[b])>max{max=len(blocks[b])}}
 for b:=0;b<6;b++{c:=2+b*4;put(s,c,7,[]string{"Laboral","Sábado","Domingo y Festivos"}[b/2]);put(s,c,8,[]string{"Diurno","Nocturno"}[b%2]);for r:=7;r<=8;r++{a,_:=excelize.CoordinatesToCellName(c,r);z,_:=excelize.CoordinatesToCellName(c+3,r);ck(f.MergeCell(s,a,z))};for j,v:=range []string{"IDA","TB","RET","TB"}{put(s,c+j,9,v)}}
 ck(f.SetCellStyle(s,"A7","Y9",head));ck(f.SetColWidth(s,"A","A",23));ck(f.SetColWidth(s,"B","Y",13))
 for i:=0;i<max;i++{put(s,1,i+10,i+1);for b:=0;b<12;b++{c:=2+b*2;a,_:=excelize.CoordinatesToCellName(c,i+10);z,_:=excelize.CoordinatesToCellName(c+1,i+10);st:=body;if b%4>=2{st=night};ck(f.SetCellStyle(s,a,z,st));if i<len(blocks[b]){d:=blocks[b][i];t,_:=time.Parse("15:04:05",d[5]);put(s,c,i+10,float64(t.Hour()*3600+t.Minute()*60+t.Second())/86400);ck(f.SetCellStyle(s,a,a,ts));put(s,c+1,i+10,d[8])}}}
 ck(f.SetPanes(s,&excelize.Panes{Freeze:true,YSplit:9,TopLeftCell:"A10",ActivePane:"bottomLeft"}))
 }
 return err
}

func resolveUsers(rows []Departure, refs []string, log func(string))error{
 codes:=map[string]map[string]bool{}
 add:=func(u,ts,user string){if u==""||ts==""||user==""{return};k:=u+"|"+ts;if codes[k]==nil{codes[k]=map[string]bool{}};codes[k][user]=true}
 for _,d:=range rows{add(d[0],d[1],d[2])}
 read:=func(f *excelize.File)error{defer f.Close();for _,s:=range f.GetSheetList(){rr,e:=f.GetRows(s,excelize.Options{RawCellValue:true});if e!=nil{return e};for h,r:=range rr{if h>24{break};c:=annexColumns(r);if c[0]<0||c[1]<0||c[2]<0{continue};for _,v:=range rr[h+1:]{add(val(v,c[0]),val(v,c[1]),val(v,c[2]))};break}};return nil}
 for _,p:=range refs{if p==""{continue};if strings.EqualFold(filepath.Ext(p),".zip"){z,e:=zip.OpenReader(p);if e!=nil{return e};for _,entry:=range z.File{if !strings.EqualFold(filepath.Ext(entry.Name),".xlsx"){continue};rd,e:=entry.Open();if e!=nil{z.Close();return e};f,e:=excelize.OpenReader(rd);rd.Close();if e!=nil{z.Close();return e};if e=read(f);e!=nil{z.Close();return e}};z.Close()}else{f,e:=excelize.OpenFile(p);if e!=nil{return e};if e=read(f);e!=nil{return e}}}
 missing:=map[string]bool{};filled:=0
 for i,d:=range rows{if d[2]!=""{continue};k:=d[0]+"|"+d[1];if len(codes[k])==1{for v:=range codes[k]{rows[i][2]=v;filled++}}else{missing[k]=true}}
 for k:=range missing{log("ADVERTENCIA: Código Usuario sin equivalencia inequívoca: "+k)}
 log(fmt.Sprintf("Códigos recuperados: %d salidas; recorridos sin equivalencia: %d",filled,len(missing)));return nil
}

func writeMulti(f *excelize.File,all []Departure,metas map[string]AnnexMeta)error{
 if e:=writeDepartures(f,all,AnnexMeta{},false);e!=nil{return e}
 units:=[]string{};for u:=range metas{units=append(units,u)};sort.Strings(units)
 for _,u:=range units{
  var rows []Departure;for _,d:=range all{if d[0]==u{rows=append(rows,d)}}
  part:=excelize.NewFile()
  if e:=writeDepartures(part,rows,metas[u],true);e!=nil{part.Close();return e}
  for _,s:=range part.GetSheetList(){
   if s=="Salidas"{continue}
   name:="U"+u+"_"+s
   if _,e:=f.NewSheet(name);e!=nil{part.Close();return e}
   rr,e:=part.GetRows(s,excelize.Options{RawCellValue:true});if e!=nil{part.Close();return e}
   for i,r:=range rr{for j,v:=range r{if v==""{continue};a,_:=excelize.CoordinatesToCellName(j+1,i+1);var value interface{}=v;if s!="Capacidades"&&i>=9&&j%2==1{if n,e:=strconv.ParseFloat(v,64);e==nil{value=n}};if e=f.SetCellValue(name,a,value);e!=nil{part.Close();return e};old,_:=part.GetCellStyle(s,a);if old!=0{st,e:=part.GetStyle(old);if e!=nil{part.Close();return e};id,e:=f.NewStyle(st);if e!=nil{part.Close();return e};if e=f.SetCellStyle(name,a,a,id);e!=nil{part.Close();return e}}}}
   merges,e:=part.GetMergeCells(s);if e!=nil{part.Close();return e};for _,m:=range merges{if e=f.MergeCell(name,m.GetStartAxis(),m.GetEndAxis());e!=nil{part.Close();return e}}
   for j:=1;j<=25;j++{col,_:=excelize.ColumnNumberToName(j);w,_:=part.GetColWidth(s,col);if e=f.SetColWidth(name,col,col,w);e!=nil{part.Close();return e}}
  };part.Close()
 };return nil
}
