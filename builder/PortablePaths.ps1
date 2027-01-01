# .NET ZIP APIs handle literal bracketed and Unicode paths in Windows PowerShell
# 5.1, where Compress-Archive can incorrectly re-interpret literal paths.
Add-Type -AssemblyName System.IO.Compression,System.IO.Compression.FileSystem

function NewPortableZip([string[]]$files,[string]$destination) {
 $zipPath = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($destination)
 $archive = [IO.Compression.ZipFile]::Open($zipPath,[IO.Compression.ZipArchiveMode]::Create)
 try {
  foreach ($file in $files) {
   $item = Get-Item -LiteralPath $file
   if ($item.PSIsContainer) { throw "Solo se admiten archivos: $file" }
   [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive,$item.FullName,$item.Name,[IO.Compression.CompressionLevel]::Optimal) | Out-Null
  }
 } finally { $archive.Dispose() }
}

function Download([string]$url,[string]$file,[string]$sha) {
 if ($sha -notmatch '^[a-fA-F0-9]{64}$') { throw 'SHA256 oficial no disponible' }
 if (!(Test-Path -LiteralPath $file) -or (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash -ne $sha) {
  if ($Offline) { throw "Descarga no disponible sin Internet: $file" }
  Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile "$file.part"
  if ((Get-FileHash -LiteralPath "$file.part" -Algorithm SHA256).Hash -ne $sha) { Remove-Item -LiteralPath "$file.part"; throw 'SHA256 incorrecto' }
  Move-Item -LiteralPath "$file.part" -Destination $file -Force
 }
}
function InstallZip([string]$zip,[string]$target,[string]$relative) {
 $temp = "$target.install"
 if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Recurse -Force }
 # Preflight each entry before extracting verified tool archives.
 $archive = [IO.Compression.ZipFile]::OpenRead($zip)
 try {
  $prefix = [IO.Path]::GetFullPath($temp).TrimEnd([char]92) + [IO.Path]::DirectorySeparatorChar
  foreach ($entry in $archive.Entries) {
   $name = $entry.FullName
   if ([IO.Path]::IsPathRooted($name) -or $name.Contains(':')) { throw 'Ruta no permitida en ZIP de herramientas' }
   $full = [IO.Path]::GetFullPath([IO.Path]::Combine($temp,$name))
   if (!$full.StartsWith($prefix,[StringComparison]::OrdinalIgnoreCase)) { throw 'Ruta fuera del directorio de herramientas' }
  }
 } finally { $archive.Dispose() }
 [IO.Compression.ZipFile]::ExtractToDirectory($zip,$temp)
 if (!(Test-Path -LiteralPath (Join-Path $temp $relative))) { throw 'ZIP de herramientas invalido' }
 if (Test-Path -LiteralPath $target) { Remove-Item -LiteralPath $target -Recurse -Force }
 Move-Item -LiteralPath $temp -Destination $target
}
