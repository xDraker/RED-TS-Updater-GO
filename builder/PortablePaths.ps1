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
 Expand-Archive -LiteralPath $zip -DestinationPath $temp
 if (!(Test-Path -LiteralPath (Join-Path $temp $relative))) { throw 'ZIP de herramientas invalido' }
 if (Test-Path -LiteralPath $target) { Remove-Item -LiteralPath $target -Recurse -Force }
 Move-Item -LiteralPath $temp -Destination $target
}
