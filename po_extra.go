package main
import (
 "archive/zip"
 "fmt"
 "os"
 "path/filepath"
 "sort"
 "strconv"
 "strings"
 "github.com/xuri/excelize/v2"
)
func processPO1(source,dest string,log func(string))error{
 dir,e:=os.MkdirTemp("","redts-po1-*");if e!=nil{return e};defer os.RemoveAll(dir)
 archive:=source
 if source==""||strings.HasPrefix(strings.ToLower(source),"https://"){archive,e=poDownload(source,dir,log);if e!=nil{return e}}
 var rows []Row;var sources []Source
 seen:=map[string]bool{};found:=map[string]bool{};budget:=poMaxBytes
 e=poWalk(archive,"",dir,0,&budget,func(z *zip.File,name string)error{
 u:=poUnit(name);if u!=""{seen[u]=true};if poAnnex(name)!=1{return nil}
 if z.UncompressedSize64>512<<20{return fmt.Errorf("Excel demasiado grande: %s",name)}
 rr,src,e:=readAnnex(z);if e!=nil{return fmt.Errorf("%s: %w",name,e)}
 if u==""{u=poNumber(src.Unit)};if u==""{return fmt.Errorf("unidad desconocida: %s",name)}
 if found[u]{return fmt.Errorf("Anexo 1 duplicado U%s",u)}
 for _,r:=range rr{if poNumber(r[0])!=u{return fmt.Errorf("unidad de fila incompatible: %s",name)}}
 found[u]=true;src.Unit=u;src.File=name;sources=append(sources,src);rows=append(rows,rr...);log(fmt.Sprintf("U%s: %d registros",u,len(rr)));return nil
 });if e!=nil{return e}
 if len(rows)==0{return fmt.Errorf("sin Anexos 1")}
 for u:=range seen{if !found[u]{return fmt.Errorf("falta Anexo 1 de U%s",u)}}
 if _,e=index(rows);e!=nil{return e}
 sort.SliceStable(rows,func(i,j int)bool{a,_:=strconv.Atoi(rows[i][0]);b,_:=strconv.Atoi(rows[j][0]);if a!=b{return a<b};return rows[i].key()<rows[j].key()})
 f:=excelize.NewFile();defer f.Close();s:="Horarios";if e=f.SetSheetName("Sheet1",s);e!=nil{return e}
 if e=f.SetSheetRow(s,"A2",&[]string{"Unidad","Código Usuario Servicio","Sentido","Tipo Día","Tramo Horario","Hora inicio","Hora término"});e!=nil{return e}
 style,e:=f.NewStyle(&excelize.Style{Font:&excelize.Font{Bold:true,Color:"FFFFFF"},Fill:excelize.Fill{Type:"pattern",Pattern:1,Color:[]string{"4472C4"}}});if e!=nil{return e}
 if e=f.SetCellStyle(s,"A2","G2",style);e!=nil{return e}
 if e=writeOutput(f,s,nil,rows,sources,nil);e!=nil{return e}
 if e=f.SetCellValue("Control actualización","A3","Sin Excel base: no se compararon versiones");e!=nil{return e}
 if e=f.SetCellValue("Control actualización",fmt.Sprintf("A%d",20+len(sources)),"Consolidación inicial de Anexos 1; sin comparación histórica.");e!=nil{return e}
 if e=os.MkdirAll(filepath.Dir(dest),0755);e!=nil{return e}
 tmp,e:=os.CreateTemp(filepath.Dir(dest),"redts-*.xlsx");if e!=nil{return e};p:=tmp.Name();tmp.Close();defer os.Remove(p)
 if e=f.SaveAs(p);e!=nil{return e};if e=checkStop();e!=nil{return e};return os.Rename(p,dest)
}
func compressedOutput(dest string,overwrite bool,run func(string)error)error{
 if _,e:=os.Stat(dest);e==nil&&!overwrite{return fmt.Errorf("destino existente: %s",dest)}
 dir,e:=os.MkdirTemp("","redts-output-*");if e!=nil{return e};defer os.RemoveAll(dir)
 if e=run(dir);e!=nil{return e}
 if e=os.MkdirAll(filepath.Dir(dest),0755);e!=nil{return e}
 f,e:=os.CreateTemp(filepath.Dir(dest),"redts-*.zip");if e!=nil{return e};p:=f.Name();defer os.Remove(p);defer f.Close()
 z:=zip.NewWriter(f)
 e=filepath.Walk(dir,func(path string,info os.FileInfo,e error)error{if e!=nil{return e};if info.IsDir(){return nil};if e=checkStop();e!=nil{return e};rel,e:=filepath.Rel(dir,path);if e!=nil{return e};w,e:=z.Create(filepath.ToSlash(rel));if e!=nil{return e};r,e:=os.Open(path);if e!=nil{return e};defer r.Close();return poCopy(w,r,info.Size(),nil)})
 ce:=z.Close();fe:=f.Close();if e!=nil{return e};if ce!=nil{return ce};if fe!=nil{return fe};if e=checkStop();e!=nil{return e};return os.Rename(p,dest)
}
