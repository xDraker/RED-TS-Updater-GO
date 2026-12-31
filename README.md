<p align="center">
  <img src="assets/logo.png" alt="RED/TS Updater" width="240">
</p>

# RED-TS Updater GO

![Go](https://img.shields.io/badge/Go-1.23.2-00ADD8?logo=go&logoColor=white)
![Windows](https://img.shields.io/badge/Windows-x64-0078D4?logo=windows&logoColor=white)
![Version](https://img.shields.io/badge/versión-2.5.0%20dev-orange)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
![Portable](https://img.shields.io/badge/distribución-portable-2ea44f)

Aplicación de escritorio para actualizar y consolidar los horarios de operación de RED-TS a partir de un Excel base vigente y los Anexos N.º 1 distribuidos en un archivo ZIP.

Reimplementada en Go con interfaz gráfica nativa Win32 y Excelize, con el objetivo de ofrecer un ejecutable compacto, autónomo y sin instalación.

## Descarga

[**Descargar una versión publicada**](https://github.com/xDraker/RED-TS-Updater-GO/releases) · [**Descargar compilaciones de desarrollo desde GitHub Actions**](https://github.com/xDraker/RED-TS-Updater-GO/actions)

En la sección **Artifacts**, descarga `RED-TS-Updater`, descomprime el artefacto y ejecuta `RED-TS-Updater.exe`. GitHub puede requerir iniciar sesión. Los artefactos tienen una retención de 30 días.

Las nuevas publicaciones ofrecen `RED-TS-Updater.exe` y `RED-TS-Updater.zip` con nombres fijos para reemplazar fácilmente la copia anterior. Comprueba su integridad con `SHA256SUMS.txt` (EXE) y `RED-TS-Updater.zip.sha256` (ZIP). El ZIP contiene el ejecutable y los avisos de licencia. La versión sigue identificada en la aplicación y en la etiqueta de GitHub. El EXE no tiene firma Authenticode. Las publicaciones anteriores, incluida v2.5.0, pueden conservar nombres versionados.

## Módulos disponibles (v2.5.0)

- Anexo 1: actualización de horarios.
- Anexo 8: consolidación de itinerarios originales y convertidos.
- Anexo 4 → 8: conversión de salidas comerciales.
- PO DTPM: descarga y procesamiento mixto del PO Consolidado vigente.
- Para Anexos 8: salida consolidada, por unidad o ambas.

## Características

- Cancelación controlada mediante el botón DETENER PROCESO; los archivos ya guardados se conservan.

- Apertura automática de la carpeta de salida al completar el proceso.
- Ejecutable único para Windows x64, sin consola ni instalador.
- No requiere Go, Python, .NET ni Microsoft Excel en el equipo de destino.
- Lectura de anexos XLSX/XLSM directamente desde ZIP.
- Detección dinámica de encabezados y unidades de servicio.
- Uso del Código Usuario Servicio (columna C del anexo).
- Conservación de unidades ausentes del ZIP y estilos de la fila modelo del Excel base.
- Normalización de horas a HH:mm:ss y comparación semántica.
- Detección de claves duplicadas y registros incompletos.
- Registro de procesamiento y generación de hojas de control y cambios.

## Descarga automática desde Anexo 4 → 8

En la pestaña **Anexo 4 → 8**, dejar vacío el campo de origen, consultar los anexos DTPM, seleccionar los deseados en la lista múltiple, seleccionar el destino y pulsar **Convertir Anexo 4 a 8**. El ZIP temporal se reutiliza; **Descartar caché** elimina la copia anterior. El programa descargará el ZIP consolidado vigente, pero procesará únicamente los Anexos 4 de las unidades distintas de U2, U3, U4 y U5. El módulo PO DTPM conserva el procesamiento mixto de todas las unidades. Si se selecciona un Excel o ZIP local, se mantiene la conversión manual de Anexo 4.

En Anexo 8, activar la descarga DTPM y consultar el listado antes de consolidar. Se puede combinar con un Excel o ZIP local. El listado se obtiene del ZIP consolidado descargado temporalmente; no se descargan Excel individuales.

## PO Consolidado DTPM

1. Abrir la pestaña **PO DTPM**.
2. Dejar vacío el origen (o pegar https://www.dtpm.cl/index.php/programa-de-operacion) para buscar el enlace **Consolidado PO vigente**. Como alternativa, pegar una URL HTTPS directa al ZIP oficial del DTPM o seleccionar el ZIP local.
3. Para verificar cobertura, indicar la nómina esperada, por ejemplo U2,U3,U4,U5,U8. Sin nómina reconocida, la aplicación informa cobertura parcial.
4. Elegir Consolidado, Por unidad o Ambos y seleccionar el destino.
5. Pulsar **DESCARGAR Y PROCESAR PO**.

| Unidad | Anexo utilizado |
| --- | --- |
| U2, U3, U4, U5 | Anexo 8 original |
| Demás unidades | Anexo 4 convertido a Anexo 8 |

Se ignoran los anexos no aplicables; se recuperan equivalencias de los Anexos 1 y los anexos seleccionados, además de la referencia opcional. El programa rechaza duplicados y anexos requeridos ausentes para las unidades reconocidas en el ZIP. Si faltara una unidad completa del archivo, será necesario contrastar con la publicación oficial. No se sustituye un Anexo 8 faltante por un Anexo 4.

Se admiten archivos XLSX/XLSM y ZIP anidados. El ZIP descargado y los ZIP intermedios son temporales; no se modifica el archivo local. Se conserva el flujo de cancelación, el formato del generador de itinerarios y la apertura de la carpeta de salida. Solo se aceptan descargas HTTPS de dtpm.cl y www.dtpm.cl. La compatibilidad con la estructura y encabezados del ZIP real requiere validación.

## Referencias de códigos de servicio

Se recuperan también códigos desde las hojas de itinerarios del propio Anexo 8. Al generar un Anexo 8 (también desde Anexo 4 o PO), un Código Usuario faltante o contradictorio bloquea todas las salidas de esa ejecución, incluido el ZIP si se seleccionó. El programa guarda un Excel separado **Control códigos - ….xlsx** junto al destino seleccionado e indica su ruta en el registro. El informe identifica Unidad, Código TS, cantidad de salidas y códigos encontrados; no contiene horarios operativos. La generación independiente de Anexo 1 no cambia.

En Anexo 8 y Anexo 4 → 8 se puede seleccionar un Excel o ZIP de referencia con Unidad, Código TS y Código Usuario. Las equivalencias ambiguas o ausentes no se inventan. Las diferencias de mayúsculas y minúsculas no crean conflictos; se conserva la escritura de los códigos ya informados. También se leen las cabeceras de itinerarios oficiales.

## Uso

1. Ejecutar `RED-TS-Updater.exe`.
2. Seleccionar el Excel base vigente (.xlsx).
3. Seleccionar el ZIP con los Anexos N.º 1.
4. Indicar el archivo Excel de salida.
5. Pulsar **PROCESAR ACTUALIZACIÓN**.
6. Revisar el registro y abrir el Excel generado.

El destino debe ser distinto de los archivos de entrada. Se recomienda utilizar un nombre nuevo durante las pruebas.

El programa prepara el ZIP o Excel junto al destino antes de reemplazarlo. Si un archivo está abierto en Excel, ciérralo y vuelve a intentar. Para exportaciones de varios Excel, primero se generan todos y se intenta restaurar el conjunto anterior si falla la publicación de uno. Si no se puede completar la restauración, el error indica dónde quedó la copia anterior. Esta restauración no cubre un apagado abrupto ni garantiza recuperación si se cae la carpeta de red durante la operación; para entregas críticas de varios archivos, usa **ZIP**, que se publica como un solo archivo.

## Resultado

El libro actualizado contiene las siete columnas operacionales:

| Columna | Contenido |
| --- | --- |
| A | Unidad |
| B | Código Usuario Servicio |
| C | Sentido |
| D | Tipo Día |
| E | Tramo Horario |
| F | Hora Inicio |
| G | Hora Término |

Se generan también las hojas **Control actualización** y **Cambios**, con estadísticas, fuentes y diferencias clasificadas como horario modificado, cambio de unidad, cambio de unidad y horario, registro nuevo o retirado.

Con base, el Anexo 1 guarda las horas como texto HH:mm:ss. Sin base y en Anexo 8 se usan horas numéricas de Excel con segundos. Por ejemplo, 05:30 y 05:30:00 se consideran equivalentes al comparar horarios.

## Controles antes de exportar

- Cada unidad de Anexo 1 debe tener un solo libro. Comprueba que la carpeta, la cabecera identificable y las filas correspondan a la misma unidad. Un registro con datos y sin unidad detiene el proceso.
- En el Anexo 8 original conserva el orden Unidad, Código TS, Código Usuario, Sentido, Tipo Día, Hora Salida, MH, Periodo y Tipo Bus. Si hay dos tablas visibles de salidas, prepara una copia con una sola tabla. En la conversión de Anexo 4 se excluye FS en Sentido. Las salidas idénticas se conservan y se avisa en el registro.
- Los ZIP manuales y de PO admiten cuatro niveles anidados, con presupuesto acumulado de 4 GiB para archivos internos ZIP y Excel. Cada libro en el ZIP puede ocupar hasta 512 MiB.
- Si hay datos auxiliares desde H y el servicio de esa fila cambia, trabaja con una copia de A:G y conserva la base original. Renombra las hojas propias llamadas **Cambios** o **Control actualización** antes de procesar.
- Usa Tab y Mayús+Tab para recorrer los controles. Espacio activa la opción enfocada. Escape cierra el selector o solicita detener la tarea en curso. La ventana admite cambio de tamaño y desplazamiento.
- Sin compresión, **Por unidad** crea una carpeta con sufijo ` - por unidad`. El PO integral crea una carpeta nueva con sufijo ` - PO`. **Ambos** en Anexos genera el Excel y la carpeta de unidades. La aplicación pregunta antes de reemplazar cada archivo existente.

## Verificación y recuperación

La aplicación vuelve a abrir los libros antes de publicarlos, compara las filas operacionales con los registros preparados y comprueba la integridad de los miembros ZIP. Detener durante una operación de Excel puede tardar hasta el siguiente punto de cancelación.

Si el equipo se apaga durante una publicación de varios archivos, busca `.redts-recovery-*.json` en la carpeta del primer destino. Guarda una copia de esa carpeta y de las subcarpetas antes de intervenir. El registro identifica el destino (`Destination`), el temporal (`Prepared`) y el respaldo anterior (`Previous`). Un respaldo vacío significa que no existía archivo previo. Compara los libros y restaura solo desde una copia verificada. El programa evita restaurar automáticamente a partir de un registro que pudiera estar desactualizado. Un fallo de restauración informa la ruta del registro.

## Compilador portable local

Ejecuta `Compilar.cmd` desde una copia del repositorio para preparar Go y MinGit sin instalación y compilar una rama, etiqueta o PR (por ejemplo `pr/10`). No consume minutos de GitHub Actions. Consulta [la guía del compilador](builder/README.md).

## Compilación desde el código fuente

Requisitos de desarrollo: Go 1.23.2 o compatible y acceso a las dependencias de Excelize 2.9.1.

En PowerShell:

```powershell
git clone https://github.com/xDraker/RED-TS-Updater-GO.git
cd RED-TS-Updater-GO
go mod download
go mod verify
go mod tidy -diff
go vet ./...
go test ./...
$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"
go build -trimpath -ldflags "-s -w -H=windowsgui" -o RED-TS-Updater.exe .
Get-FileHash RED-TS-Updater.exe -Algorithm SHA256
```

## Estructura del proyecto

```text
RED-TS-Updater-GO/
├── main_windows.go   # Interfaz gráfica Win32
├── engine.go         # Lectura, consolidación y comparación
├── po_dtpm.go        # Descarga y selección de anexos del PO Consolidado
├── po_dtpm_test.go   # Pruebas de selección y consolidación mixta
├── output.go         # Generación del Excel actualizado
├── engine_test.go    # Pruebas unitarias
├── go.mod            # Dependencias
├── go.sum            # Sumas de los módulos
└── README.md         # Documentación
```

## Integración continua

El [Pull Request #1](https://github.com/xDraker/RED-TS-Updater-GO/pull/1) incorpora el workflow de GitHub Actions para verificar dependencias, ejecutar pruebas y compilar el EXE Windows x64. La primera compilación corregida fue exitosa.

## Estado y limitaciones

- Pendiente validar resultados con anexos operacionales reales, incluidos traslados entre unidades.
- Pendiente repetir la prueba de reemplazo con el EXE candidato en una carpeta de red corporativa (UNC).
- La interfaz preliminar no incluye arrastrar y soltar.
- Las compilaciones de CI no se publican como versiones estables.

## Proyecto original

Migración del [RED-TS Updater en C#/.NET](https://github.com/xDraker/RED-TS-Updater) a Go. El repositorio original se conserva como respaldo.

Herramienta de apoyo operacional independiente; no constituye una aplicación oficial de RED Movilidad.

## Novedades de 2.4.0 Preview

- Descarga automática de Anexos 8 U2–U5 y opción de incluirlos en la conversión mixta.
- Referencias adicionales de códigos visibles en modo manual; recuperación oficial de equivalencias.
- Horarios RED/TS y Anexos 8 desde una descarga del PO; ZIP opcional y nombres independientes por pestaña.
- Consulte [CHANGELOG.md](CHANGELOG.md). Validación integral pendiente.

## Licencia

Copyright (c) 2026 xDraker. El código propio de RED/TS Updater GO se distribuye bajo la [licencia MIT](LICENSE). Las dependencias y otros componentes de terceros conservan sus respectivas licencias y avisos.

RED/TS Updater es una herramienta independiente, no oficial ni afiliada al DTPM. La licencia del software no concede derechos sobre los datos operacionales, documentos, marcas ni otros recursos de terceros. El software se proporciona sin garantías, conforme a la licencia MIT.

## Desarrollo con asistencia de inteligencia artificial

<a href="https://ai-label.org/index_es.html"><img src="assets/ai-label_banner-assisted-by-ai_es.svg" alt="Con asistencia de IA" width="160"></a>

RED/TS Updater GO es desarrollado bajo la dirección de xDraker con asistencia de inteligencia artificial, principalmente ChatGPT de OpenAI. La asistencia incluye generación y revisión de código, resolución de errores, diseño de interfaz, documentación y automatización. Los requisitos y decisiones del proyecto están bajo supervisión humana; la validación funcional continúa en curso.

El proyecto adopta la etiqueta **Con asistencia de IA** de [AI Label](https://ai-label.org/index_es.html). El símbolo original se distribuye bajo CC0, independientemente de la licencia MIT del código propio.

## Publicar una versión

Solo el envío intencional de una etiqueta nueva `vX.Y.Z` que apunte a un commit de `main` publica una versión. Por ejemplo, una vez elegido y autorizado el número, crea la etiqueta sobre el commit aprobado (`git tag -a vX.Y.Z <commit-aprobado> -m "RED-TS Updater GO vX.Y.Z"`) y envía únicamente esa etiqueta (`git push origin refs/tags/vX.Y.Z`). No vuelvas a usar ni muevas etiquetas publicadas.

El workflow primero prueba y compila el EXE en Windows, ejecuta las pruebas de la interfaz sobre ese EXE y comprueba el ZIP descargado. Solo entonces publica el ZIP y su SHA-256 en GitHub Releases. Los PR, los merges a `main` y las ejecuciones manuales de CI generan artefactos de prueba, sin publicar.
