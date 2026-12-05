# RED-TS Updater v2.0.0 — migración preliminar

Go 1.23, Excelize 2.9.1, Win32 sin CGO. Ejecutar `go mod tidy`, `go test ./...` y `go build -trimpath -ldflags "-s -w -H=windowsgui" -o RED-TS-Updater.exe .` en Windows con CGO_ENABLED=0.

Seleccionar Excel base, ZIP y destino. Conserva unidades no incluidas, compara horarios semánticamente y genera hojas de control y cambios. Los anexos se leen directamente del ZIP. La GUI preliminar no incluye arrastrar y soltar ni apertura automática de carpeta. Pendiente validar con anexos reales y Windows; no distribuir como versión estable hasta completar pruebas.
