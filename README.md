<p align="center">
  <img src="assets/logo.png" alt="RED/TS Updater" width="240">
</p>

# RED-TS Updater GO

![Go](https://img.shields.io/badge/Go-1.23.2-00ADD8?logo=go&logoColor=white)
![Windows](https://img.shields.io/badge/Windows-x64-0078D4?logo=windows&logoColor=white)
![Version](https://img.shields.io/badge/versión-2.5.1%20dev-orange)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
![Portable](https://img.shields.io/badge/distribución-portable-2ea44f)

Aplicación de escritorio para actualizar y consolidar los horarios de operación de RED-TS a partir de un Excel base vigente y los Anexos N.º 1 distribuidos en un archivo ZIP.

Reimplementada en Go con interfaz gráfica nativa Win32 y Excelize, con el objetivo de ofrecer un ejecutable compacto, autónomo y sin instalación.

## Descarga

[**Descargar una versión publicada**](https://github.com/xDraker/RED-TS-Updater-GO/releases) · [**Descargar compilaciones de desarrollo desde GitHub Actions**](https://github.com/xDraker/RED-TS-Updater-GO/actions)

En la sección **Artifacts**, descarga `RED-TS-Updater`, descomprime el artefacto y ejecuta `RED-TS-Updater.exe`. GitHub puede requerir iniciar sesión. Los artefactos tienen una retención de 30 días.

Las nuevas publicaciones ofrecen `RED-TS-Updater.exe` y `RED-TS-Updater.zip` con nombres fijos para reemplazar fácilmente la copia anterior. Comprueba su integridad con `SHA256SUMS.txt` (EXE) y `RED-TS-Updater.zip.sha256` (ZIP). El ZIP contiene el ejecutable y los avisos de licencia. La versión sigue identificada en la aplicación y en la etiqueta de GitHub. El EXE no tiene firma Authenticode. Las publicaciones más antiguas pueden conservar nombres versionados.

## Módulos disponibles (v2.5.1)

- Anexo 1: actualización de horarios.
- Anexo 8: consolidación de itinerarios originales y convertidos.
- Anexo 4 → 8: conversión de salidas comerciales.
- PO DTPM: descarga y procesamiento mixto del PO Consolidado vigente.
- Para Anexos 8: salida consolidada, por unidad o ambas.

## Características

- Cancelación controlada mediante el botón DETENER PROCESO; los archivos ya guardados se conservan. El estado diferencia consulta, procesamiento, detención solicitada, cancelación, error y éxito. El indicador de actividad es indeterminado: no representa un porcentaje de avance. Detener cancela la descarga HTTP y las lecturas/copias cooperativas; en operaciones internas de Excelize se espera al siguiente punto seguro. Los temporales de una descarga fallida no sustituyen el ZIP válido. Se conserva el registro al finalizar.

- Ventana y selector DTPM adaptables al área útil del monitor; los controles se reorganizan al reducir el ancho. El desplazamiento vertical conserva el acceso a las acciones y el registro, sin reducir el tamaño de la letra. Escalado DPI de Windows al cambiar de monitor.

- Apertura automática de la carpeta de salida al completar el proceso.
- Ejecutable único para Windows x64, sin consola ni instalador.
- No requiere Go, Python, .NET ni Microsoft Excel en el equipo de destino.
- Lectura de anexos XLSX/XLSM directamente desde ZIP.
- Detección dinámica de encabezados y unidades de servicio.
- Uso del Código Usuario Servicio (columna C del anexo).
- Conservación de unidades ausentes del ZIP y estilos de la fila modelo del Excel base.
- Normalización de horas a HH:mm o HH:mm:ss y comparación semántica.
- Detección de claves duplicadas y registros incompletos.
- Registro de procesamiento y generación de hojas de control y cambios.

- Navegación por teclado: Tab y Mayús+Tab recorren los controles visibles y habilitados; Espacio o Enter activa el botón enfocado. Enter en un campo de texto no inicia el proceso. Escape cierra el selector sin guardar cambios o vuelve a la pestaña activa; durante el procesamiento enfoca DETENER PROCESO sin cancelar automáticamente.

La geometría de las cuatro pestañas y del selector se comprueba automáticamente a 100 %, 125 % y 150 % de escala, incluyendo áreas reducidas. La CI de Windows también redimensiona el EXE real y verifica el acceso por desplazamiento. La comprobación visual en monitores físicos con distintos DPI permanece pendiente.

## Descarga automática desde Anexo 4 → 8

En la pestaña **Anexo 4 → 8**, dejar vacío el campo de origen, consultar los anexos DTPM, seleccionar los deseados en la lista múltiple, seleccionar el destino y pulsar **CONVERTIR ANEXO 4 A 8 (AUTO / MANUAL)**. El ZIP temporal se reutiliza; Actualizar listado descarta la copia anterior. El programa descargará el ZIP consolidado vigente, pero procesará únicamente los Anexos 4 de las unidades distintas de U2, U3, U4 y U5. El módulo PO DTPM conserva el procesamiento mixto de todas las unidades. Si se selecciona un Excel o ZIP local, se mantiene la conversión manual de Anexo 4.

En Anexo 8, activar la descarga DTPM y consultar el listado antes de consolidar. Se puede combinar con un Excel o ZIP local. El listado se obtiene del ZIP consolidado descargado temporalmente; no se descargan Excel individuales.

## PO Consolidado DTPM

1. Abrir la pestaña **PO DTPM**.
2. Dejar vacío el origen (o pegar https://www.dtpm.cl/index.php/programa-de-operacion) para buscar el enlace **Consolidado PO vigente**. Como alternativa, pegar una URL HTTPS directa al ZIP oficial del DTPM o seleccionar el ZIP local.
3. Opcionalmente, seleccionar una referencia adicional de códigos.
4. Elegir Consolidado, Por unidad o Ambos y seleccionar el destino.
5. Pulsar **DESCARGAR Y PROCESAR PO**.

| Unidad | Anexo utilizado |
| --- | --- |
| U2, U3, U4, U5 | Anexo 8 original |
| Demás unidades | Anexo 4 convertido a Anexo 8 |

Se ignoran los anexos no aplicables; se recuperan equivalencias de los Anexos 1 y los anexos seleccionados, además de la referencia opcional. El programa rechaza duplicados y anexos requeridos ausentes para las unidades reconocidas en el ZIP. Si faltara una unidad completa del archivo, será necesario contrastar con la publicación oficial. No se sustituye un Anexo 8 faltante por un Anexo 4.

Se admiten archivos XLSX/XLSM y ZIP anidados. El ZIP descargado y los ZIP intermedios son temporales; no se modifica el archivo local. Se conserva el flujo de cancelación, el formato del generador de itinerarios y la apertura de la carpeta de salida. Solo se aceptan descargas HTTPS de dtpm.cl y www.dtpm.cl. La compatibilidad con la estructura y encabezados del ZIP real requiere validación.

## Catálogo opcional de servicios y sentidos (Anexo 2)

En **PO DTPM**, activar **Generar catálogo de sentidos (Anexo 2)**. La opción está
desactivada por defecto y es independiente de Anexo 1 y Anexo 8: se pueden
desmarcar ambos para producir únicamente el catálogo. Se utiliza el mismo ZIP
local u oficial ya descargado; no se consulta otro servicio ni se descargan
anexos por separado. Se genera `Catalogo servicios-sentidos.xlsx` en la carpeta o
ZIP elegidos. No cambia ningún horario ni reemplaza los archivos de origen.

Formato v1 de intercambio con RED-Servicios Updater GO: hoja `Catalogo sentidos`,
encabezados en fila 1, textos literales, una fila por Unidad/TS/Usuario/Sentido:

| Columna | Campo |
| --- | --- |
| A | Unidad |
| B | Código TS |
| C | Código Usuario |
| D | Sentido (Ida / Retorno) |
| E | Nombre Servicio |
| F | Inicio Sentido |
| G | Vigencia Desde (AAAA-MM-DD) |
| H | Vigencia Hasta (AAAA-MM-DD) |
| I | Fuente (URL oficial o nombre del ZIP local y Anexo 2; sin ruta absoluta local) |
| J | Tipo Trazado (HABITUAL si se ha observado) |
| K | Estado (CONFIRMADO / CONFLICTO / SIN CONFIRMAR) |
| L | Detalle |
| M | Versión Catálogo (1) |

`CONFIRMADO` significa que el **trazado HABITUAL** y la ficha individual exacta
coinciden en nombre e inicio de sentido, con vigencia documental inequívoca.
Las fechas rotuladas de Trazados y ficha no pueden contradecirse; si la tabla no
las contiene, se conservan las de la ficha individual. Un archivo local no
certifica autenticidad. `CONFLICTO` o `SIN CONFIRMAR` dejan E/F vacías y sólo
sirven como diagnóstico; no deben alimentar una corrección. No se toman
desvíos ni variantes como trazado habitual. No se interpreta un sentido ausente
como inexistente, tampoco se inventa un destino: `Inicio Sentido` es el cabezal
de origen, no el destino final. Sólo Ida publicada no equivale a circuito.

El consumidor debe comprobar coincidencia **exacta** de Unidad, Código TS,
Código Usuario y Sentido (sólo equivalencias de mayúsculas y Ret/Retorno/Regreso),
fecha seleccionada entre G/H inclusive y K = CONFIRMADO. No sustituir un código
por otro, no extrapolar vigencia de una unidad a otra y no deducir una inversión
de sentido por la ausencia del contrario. Por ejemplo, la publicación oficial
del 12/12/2026 contiene U4 con vencimiento 31/12/2026; no puede confirmar el
cabezal de U4 en enero de 2027. Con un catálogo parcial sólo se validan las
identidades publicadas, nunca se acredita cobertura de toda la red.

Validación opcional local con el ZIP oficial (SHA-256 indicado más abajo):
`REDTS_QA_CATALOG_ZIP=/ruta/PO-vigente_12Dic2026.zip go test -run TestCatalogOfficialOptional -v .`.
Las pruebas CI usan exclusivamente valores sintéticos.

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

El programa prepara el ZIP o Excel junto al destino antes de reemplazarlo. Reabre cada Excel preparado y compara los registros y horarios, el control de actualización y los cambios de Anexo 1, y las salidas, puntos de inicio, capacidades e itinerarios de Anexo 8. El ZIP se reabre y se verifica que contenga exactamente los archivos generados y sus sumas SHA-256. El Anexo 1 incluye en «Control actualización» las fuentes, fechas, cobertura y registros conservados por unidad. Las salidas de itinerarios incluyen «Control itinerarios» con origen, nómina esperada, selección, salidas, FS excluidas, códigos recuperados y anexos no utilizados. Los nombres de archivos locales se muestran sin rutas absolutas; las fechas documentales no certifican operación actual. El control forma parte del Excel, sin alterar las tablas de horarios. Ante una diferencia o una cancelación, no se publica el conjunto preparado. Si un archivo está abierto en Excel, ciérralo y vuelve a intentar. En Windows se admiten rutas UNC y nombres con espacios o caracteres Unicode, incluyendo rutas locales largas mediante la API de movimiento. Se rechazan nombres de dispositivo, flujos alternativos y componentes ambiguos antes de escribir. Los errores de acceso, bloqueo, ruta de red y espacio insuficiente indican cómo revisar el destino sin cambiar permisos del sistema. El uso de recursos corporativos reales depende de los permisos y políticas de ese equipo. Para exportaciones de varios Excel, primero se generan todos y se intenta restaurar el conjunto anterior si falla la publicación de uno. Si no se puede completar la restauración, el error indica dónde quedó la copia anterior. Esta restauración no cubre un apagado abrupto ni garantiza recuperación si se cae la carpeta de red durante la operación; para entregas críticas de varios archivos, usa **ZIP**, que se publica como un solo archivo.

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

Las horas se guardan como texto para evitar problemas de visualización de Excel. Por ejemplo, 05:30 y 05:30:00 se consideran equivalentes al comparar horarios.

## Compilador portable local

Ejecuta `Compilar.cmd` desde una copia del repositorio para preparar Go y MinGit sin instalación y compilar una rama, etiqueta o PR (por ejemplo `pr/10`). No consume minutos de GitHub Actions. Consulta [la guía del compilador](builder/README.md).

## Compilación desde el código fuente

Requisitos de desarrollo: Go 1.23.2 o compatible y acceso a las dependencias de Excelize 2.9.1.

Las dependencias y sus sumas de verificación se incluyen en Git. La compilación y las pruebas no deben actualizar estos archivos; utiliza `go mod tidy -diff` para comprobarlos. Ejecuta `go mod tidy` solamente al modificar deliberadamente las dependencias y revisa el diff resultante.

En PowerShell:

```powershell
git clone https://github.com/xDraker/RED-TS-Updater-GO.git
cd RED-TS-Updater-GO
go mod tidy -diff
go mod download
go mod verify
go test -mod=readonly ./...
$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"
go build -mod=readonly -trimpath -ldflags "-s -w -H=windowsgui" -o RED-TS-Updater.exe .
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
├── go.mod / go.sum   # Dependencias y verificaciones de integridad
└── README.md         # Documentación
```

## Rendimiento de itinerarios

Las hojas por servicio se escriben fila por fila con el modo streaming de Excelize. Conservan títulos, valores, colores, bordes, celdas vacías estilizadas, combinaciones, anchos e inmovilización. La validación posterior a la escritura sigue siendo obligatoria.

Medición comparativa Linux (Go 1.23.2, misma máquina y caso sintético de 100.000 salidas, 10 unidades y 261 hojas): antes 1.247.452 KiB de RSS máximo y 9,77 s; después 373.128 KiB y 3,54 s. Es una reducción del 70,1 % de memoria máxima y del 63,7 % de tiempo en ese caso, no una garantía para cualquier PO o equipo. Se excluyó la compilación de ambas mediciones.

Para reproducir el escenario, compila las pruebas de cada revisión y ejecuta el mismo caso en Linux, por separado:

```sh
go test -mod=readonly -c -o /tmp/redts-itinerarios.test .
/usr/bin/time -v /tmp/redts-itinerarios.test -test.run '^TestMultiUnit100k$' -test.count=1
```

El archivo generado por la prueba es temporal. La comprobación visual y el consumo real en Windows corporativo siguen pendientes.

## Integración continua

El workflow de GitHub Actions ejecuta pruebas y vet en Linux y Windows, verificaciones de dependencias, pruebas de cancelación con detector de carreras en Linux, pruebas del EXE real Win32, y empaquetado y verificación SHA-256 de EXE/ZIP. Una publicación por etiqueta solo puede continuar si ambos trabajos de calidad y la verificación del paquete pasan. Las compilaciones normales no publican un release.

La regresión integrada sintética verifica Anexos 1, 4 y 8, salidas a medianoche, FS excluidas, inyectados con punto de inicio, ZIP y concordancia de los Excel consolidados y por unidad. El caso de 100.000 salidas también está incluido en la suite.

### Reproducir la comparación del PO oficial

Prueba optativa local, sin descarga ni publicación automática. Usar el ZIP oficial del 12/12/2026 (SHA-256 `f79e4f8d8ffc588248a1cee5c491c5bb7e5725bd1ec9e6e89284eb3ca203d94b`), que contiene 15 unidades, 1.982 registros Anexo 1 y 142.030 salidas Anexo 8; se excluyeron 193.119 FS. La carpeta de salida debe ser nueva.

```sh
REDTS_QA_PO_ZIP=/ruta/PO-vigente_12Dic2026.zip \
REDTS_QA_OUTPUT_DIRECTORY=/tmp/resultado-redts \
go test -mod=readonly -run '^TestQualityOfficialPO$' -count=1 -v .
```

Para comparar dos carpetas generadas el mismo día, con el mismo ZIP de entrada y opciones, o dos libros Excel individuales:

```sh
python3 tools/compare_workbooks.py /tmp/resultado-anterior /tmp/resultado-candidato
```

La comparación es de solo lectura y exige inventario, valores brutos y estilos iguales (incluyendo celdas vacías con estilo), nombres y orden de hojas, combinaciones, anchos y paneles. No enmascara fechas de generación distintas. Python se utiliza únicamente para esta herramienta de auditoría opcional; no es una dependencia del EXE.

## Estado y limitaciones

- PO oficial del 12/12/2026 comparado antes/después y verificado íntegramente en los casos de la auditoría. No certifica otros PO futuros ni el catálogo operacional de una nueva vigencia.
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
