# RED-TS Updater v2.0.0 — migración preliminar

Go 1.23, Excelize 2.9.1, Win32 sin CGO. Ejecutar `go mod tidy`, `go test ./...` y `go build -trimpath -ldflags "-s -w -H=windowsgui" -o RED-TS-Updater.exe .` en Windows con CGO_ENABLED=0.

Seleccionar Excel base, ZIP y destino. Conserva unidades no incluidas, compara horarios semánticamente y genera hojas de control y cambios. Los anexos se leen directamente del ZIP. La GUI preliminar no incluye arrastrar y soltar ni apertura automática de carpeta. Pendiente validar con anexos reales y Windows; no distribuir como versión estable hasta completar pruebas.


### Servicios inyectados en el PO

El Anexo 1 no aporta equivalencias de filas cuyo «Estado del servicio» indique explícitamente «Eliminado». Para PO consolidado, el código base del Anexo 3 no contradice el código inyectado del Anexo 4 si el mismo TS termina en Y y todas sus salidas del Anexo 4 coinciden en el código con Y y traen un punto de inicio. No se elimina el sufijo ni se equiparan en otros contextos; se mantienen los bloqueos por faltantes o contradicciones reales. Si se aporta un Excel de referencia manual, sigue sujeto a la validación estricta.

Cuando el Anexo 4 trae el punto de inicio del inyectado, el Excel exportado lo registra en la hoja complementaria «Inyectados», referida a la fila de «Salidas». La hoja «Salidas» mantiene sus nueve columnas. Un punto de inicio ausente no se deduce.
