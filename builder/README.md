# Compilador portable (Windows x64)

Ejecuta Compilar.cmd desde la raiz. No requiere instalar Go ni Git ni usar GitHub Actions. Requiere Windows PowerShell 5.1, Internet para la primera preparacion y espacio para herramientas y caches.

Introduce main, una rama, una etiqueta vX.Y.Z o pr/10 para probar el PR 10. Solo compila codigo de confianza: las pruebas ejecutan codigo de la referencia elegida.

Desde PowerShell: ` .\builder\Compilar.ps1 -Ref pr/10 ` (sin espacios interiores). Opcional: -Offline reutiliza herramientas, referencias y dependencias ya almacenadas; puede fallar si falta alguna. -SkipSmoke omite las pruebas de interfaz, no las unitarias.

MinGit oficial se descarga con digest SHA-256 de GitHub y Go con SHA-256 de go.dev. MinGit se conserva una vez instalado; Go se selecciona segun go.mod. Los archivos se llaman `RED-TS-Updater.exe` y `RED-TS-Updater.zip`. La versión se muestra dentro de la aplicación como Local; la carpeta de resultados conserva el commit y la fecha para no sobrescribir compilaciones anteriores. Se generan también los comprobantes SHA-256 y el registro. No son releases oficiales. No se modifica main ni se publica nada. Las carpetas tools, cache, source, work, dist y logs son locales y se excluyen de Git.

La compilacion incluye icono, recursos de version, pruebas unitarias y pruebas de interfaz existentes. No sustituye la validacion funcional manual ni la CI de publicacion. El ejecutable no esta firmado.

### Menú inicial

Al ejecutar `Compilar.cmd` sin argumentos, elige 1 (completa, predeterminada), 2 (rápida, omite pruebas del EXE), 3 (sin conexión, con opción de omitir pruebas del EXE) o 0 (salir). Los argumentos explícitos omiten el menú. El modo offline requiere una referencia y dependencias previamente descargadas.

Las referencias actuales usan el archivo `go.sum` de Git y se rechazan cambios en los metadatos durante la descarga de módulos. Una referencia histórica sin `go.sum` conserva el procedimiento anterior y muestra una advertencia de que la resolución no es reproducible. El modo sin conexión requiere que los módulos y herramientas exactos estén en la caché.

El compilador utiliza rutas literales para sus herramientas, ZIP, caché y registro, incluidas carpetas con espacios o corchetes. No requiere privilegios de administrador; usa una carpeta de trabajo con permisos de escritura y ejecución concedidos. Si una política corporativa bloquea el ejecutable o la carpeta, consulta al administrador o utiliza un destino autorizado; el compilador no modifica políticas persistentes del equipo ni configura exclusiones de seguridad. El funcionamiento en un recurso UNC específico depende del servidor y de los permisos efectivos.
