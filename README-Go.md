# RED-TS Updater v2.0.0 — migración preliminar

Go 1.23, Excelize 2.9.1, Win32 sin CGO. Ejecutar `go mod tidy -diff`, `go mod download`, `go mod verify`, `go test -mod=readonly ./...` y `go build -mod=readonly -trimpath -ldflags "-s -w -H=windowsgui" -o RED-TS-Updater.exe .` en Windows con CGO_ENABLED=0.

Seleccionar Excel base, ZIP y destino. Conserva unidades no incluidas, compara horarios semánticamente y genera hojas de control y cambios. Los anexos se leen directamente del ZIP. La GUI preliminar no incluye arrastrar y soltar ni apertura automática de carpeta. Pendiente validar con anexos reales y Windows; no distribuir como versión estable hasta completar pruebas.


### Servicios inyectados en el PO

El Anexo 1 no aporta equivalencias de filas cuyo «Estado del servicio» indique explícitamente «Eliminado». Para PO consolidado, el código base del Anexo 3 no contradice el código inyectado del Anexo 4 si el mismo TS termina en Y y todas sus salidas del Anexo 4 coinciden en el código con Y y traen un punto de inicio. No se elimina el sufijo ni se equiparan en otros contextos; se mantienen los bloqueos por faltantes o contradicciones reales. Si se aporta un Excel de referencia manual, sigue sujeto a la validación estricta.

Cuando el Anexo 4 trae el punto de inicio del inyectado, el Excel exportado lo registra en la hoja complementaria «Inyectados», referida a la fila de «Salidas». La hoja «Salidas» mantiene sus nueve columnas. Un punto de inicio ausente no se deduce.

### Cobertura del ZIP del PO

En **PO DTPM**, para comprobar un ZIP local declarado completo, escribe en
**Unidades esperadas** la nómina de la vigencia correcta tomada de una fuente
independiente al ZIP (por ejemplo, `U2,U8`). Si dejas el campo vacío con un ZIP
local, el modo es parcial: se procesan las unidades presentes y se exigen sus
anexos aplicables, pero no se afirma que esté toda la red. Escribe la nómina
nuevamente al cambiar de vigencia si corresponde.

Para el ZIP oficial del 12/12/2026 se aplica automáticamente la [nómina publicada
por DTPM para la vigencia 2026](https://www.dtpm.cl/index.php/programas-de-operaciones/programas-de-operacion-2026-vigente-entre-el-01-01-2026-y-31-12-2026).
No se reutiliza esa nómina para una publicación desconocida: si no hay una nómina
independiente se registra una advertencia de cobertura no verificada, y se
puede indicar la nómina correcta en la pestaña **PO DTPM**.

Al verificar cobertura, el programa distingue unidades ausentes de unidades
presentes sin el anexo correspondiente y detiene la exportación sin reemplazar
la salida anterior. Para itinerarios se conserva Anexo 8 original de U2 a U5 y
Anexo 4 convertido de las demás unidades. Esta comprobación cubre la presencia
de unidades y anexos, no que una planilla individual contenga todos los servicios
o salidas operativas.
