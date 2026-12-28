# Historial de cambios

## Sin publicar

- EXE y ZIP de distribución con nombres fijos; versión conservada dentro de la aplicación y en la etiqueta.
- Descarga directa del EXE, junto con el ZIP y sus comprobantes SHA-256.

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
