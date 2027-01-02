# Historial de cambios

## 2.5.1 — 2027-01-02

### Auditado (16 PR de las fases P0–P2)
- Integridad de datos: identificación de encabezados de Anexo 8, unidades de Anexo 1, asociación de columnas auxiliares a la identidad del servicio, ZIP anidados y validación de entradas/PO.
- Distribución: dependencias reproducibles mediante go.sum, verificación de Excel/ZIP antes de reemplazar una salida, trazabilidad, rutas Windows, disposición adaptable a DPI, navegación por teclado y cancelación segura.
- Rendimiento: itinerarios con escritura de flujo (StreamWriter). En el caso sintético de 100.000 salidas, 261 hojas y 3.121.800 celdas, el benchmark redujo la memoria máxima de 1,19 GiB a 0,36 GiB y el tiempo de 9,77 s a 3,54 s. No representa un resultado garantizado en todos los equipos.
- La comparación del PO de referencia conservó 15 unidades, 1.982 registros de Anexo 1, 142.030 salidas y estilos. No se declara que una fuente DTPM futura sea idéntica.
- EXE y ZIP de distribución con nombres fijos, versión interna y metadatos Windows, avisos de licencia y SHA-256 de ambos archivos.
- Pruebas automáticas en Linux y Windows, incluidas regresiones y pruebas del EXE real en CI. Quedan pendientes pruebas físicas del nuevo EXE en Windows corporativo, monitores con DPI variados y rutas UNC; el EXE no lleva firma Authenticode.

## 2.5.0 — 2026-12-27

- Selector múltiple de anexos DTPM en Anexo 8 y Anexo 4 → 8, con inventario del ZIP temporal y reutilización de la descarga.
- Versión estable publicada mediante etiqueta v2.5.0 tras validación; compilaciones de CI identificadas como Dev.

## 2.4.0 Preview — 2026-12-08

Versión de desarrollo; no validada para producción.

### Añadido
- Declaración de desarrollo con asistencia de IA y etiqueta oficial AI Label (CC0).
- Licencia MIT para el código propio y aviso de autoría.
- Descarga del PO vigente desde DTPM y lectura de ZIP anidados.
- Generación de horarios RED/TS (Anexo 1) y Anexos 8 desde una descarga.
- Descarga selectiva de Anexos 8 originales U2–U5 y opción de incluirlos en la conversión Anexo 4 → 8.
- Compresión ZIP opcional, cancelación y apertura de carpeta al finalizar.

### Mejorado
- Recuperación de equivalencias TS/Usuario desde Anexos 1 y 3; referencias adicionales en modo manual.
- Carpeta de salida compartida y nombres independientes por pestaña.
- Formato Excel, identidad visual y logo del ejecutable y README.
- Identificación de versión y artefacto Windows x64.

### Pendiente de validación
- CI, prueba integral en Windows y verificación de códigos usuario de todas las unidades.
- No se publica etiqueta ni release hasta validar la compilación.
- Las equivalencias del PO vigente pueden diferir de anexos históricos.

## 2.3.0 Preview

Base de desarrollo anterior; no se declara estable.
