$ErrorActionPreference = 'Stop'
$root = Join-Path ([System.IO.Path]::GetTempPath()) ('RED-TS [ruta de prueba] ' + [guid]::NewGuid().ToString('N'))
[IO.Directory]::CreateDirectory($root) | Out-Null
try {
  # Load only the portable helper functions, not the build/download workflow.
  . (Join-Path $PSScriptRoot '../../builder/PortablePaths.ps1')
  $fixture = Join-Path $root 'recurso.txt'
  [IO.File]::WriteAllText($fixture, 'fixture')
  $zip = Join-Path $root 'cache [local].zip'
  Compress-Archive -LiteralPath $fixture -DestinationPath $zip
  $digest = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash
  $Offline = $true
  # A valid cached archive must be accepted without a request to the URL.
  Download 'https://invalid.example.invalid/never' $zip $digest
  $target = Join-Path $root 'herramienta [extraccion]'
  InstallZip $zip $target 'recurso.txt'
  if ([IO.File]::ReadAllText((Join-Path $target 'recurso.txt')) -ne 'fixture') { throw 'Contenido de ruta literal incorrecto' }
  # A digest mismatch offline must fail, preserving the cached file.
  $rejected = $false
  try { Download 'https://invalid.example.invalid/never' $zip ('0' * 64) } catch { $rejected = $true }
  if (!$rejected -or (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $digest) { throw 'Cache offline no protegida' }
  $log = Join-Path $root 'registro [local].txt'
  Start-Transcript -LiteralPath $log | Out-Null
  try { Write-Host 'Prueba portable de rutas literales' } finally { Stop-Transcript | Out-Null }
  if (!(Test-Path -LiteralPath $log -PathType Leaf)) { throw 'Registro literal ausente' }
} finally {
  Remove-Item -LiteralPath $root -Recurse -Force
}
