param(
 [string]$Ref,
 [switch]$Offline,
 [switch]$SkipSmoke
)
$ErrorActionPreference = 'Stop'
if ($PSBoundParameters.Count -eq 0) {
 do {
  Write-Host ''
  Write-Host 'RED/TS UPDATER GO - Compilador portable Windows x64' -ForegroundColor Cyan
  Write-Host '1. Compilacion completa (recomendada)'
  Write-Host '2. Compilacion rapida (sin pruebas del EXE)'
  Write-Host '3. Compilacion sin conexion (requiere cache previa)'
  Write-Host '0. Salir'
  $choice = Read-Host 'Selecciona una opcion [1]'
  if (!$choice) { $choice = '1' }
 } until ($choice -in @('0','1','2','3'))
 switch ($choice) {
  '0' { exit 0 }
  '2' { $SkipSmoke = $true }
  '3' {
   $Offline = $true
   $smoke = Read-Host 'Ejecutar pruebas del EXE? [S/n]'
   if ($smoke -in @('n','no')) { $SkipSmoke = $true }
  }
 }
}
if ($Offline) { Write-Host 'Modo sin conexion: se requiere una referencia previamente descargada.' }
if ($SkipSmoke) { Write-Host 'Modo rapido: se omiten las pruebas del EXE.' }
else { Write-Host 'Las pruebas del EXE abriran y cerraran varias ventanas automaticamente.' }
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$root = $PSScriptRoot
$repo = 'https://github.com/xDraker/RED-TS-Updater-GO.git'
foreach ($name in @('tools','cache','source','dist','logs','work')) {
 New-Item -ItemType Directory -Force (Join-Path $root $name) | Out-Null
}
function Run([string]$exe, [string[]]$arguments) {
 & $exe @arguments
 if ($LASTEXITCODE -ne 0) { throw "$exe fallo con codigo $LASTEXITCODE" }
}
function Download([string]$url,[string]$file,[string]$sha) {
 if ($sha -notmatch '^[a-fA-F0-9]{64}$') { throw 'SHA256 oficial no disponible' }
 if (!(Test-Path $file) -or (Get-FileHash $file -Algorithm SHA256).Hash -ne $sha) {
  if ($Offline) { throw "Descarga no disponible sin Internet: $file" }
  Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile "$file.part"
  if ((Get-FileHash "$file.part" -Algorithm SHA256).Hash -ne $sha) { Remove-Item "$file.part"; throw 'SHA256 incorrecto' }
  Move-Item "$file.part" $file -Force
 }
}
function InstallZip([string]$zip,[string]$target,[string]$relative) {
 $temp = "$target.install"
 if (Test-Path $temp) { Remove-Item $temp -Recurse -Force }
 Expand-Archive -LiteralPath $zip -DestinationPath $temp
 if (!(Test-Path (Join-Path $temp $relative))) { throw 'ZIP de herramientas invalido' }
 if (Test-Path $target) { Remove-Item $target -Recurse -Force }
 Move-Item $temp $target
}
$log = Join-Path $root ("logs\build-" + (Get-Date -Format 'yyyyMMdd-HHmmss') + ".txt")
Start-Transcript -Path $log | Out-Null
try {
 $gitDir = Join-Path $root 'tools\git'
 $git = Join-Path $gitDir 'cmd\git.exe'
 if (!(Test-Path $git)) {
  if ($Offline) { throw 'MinGit no instalado' }
  $release = Invoke-RestMethod 'https://api.github.com/repos/git-for-windows/git/releases/latest'
  $asset = @($release.assets | Where-Object { $_.name -match '^MinGit-[0-9.]+-64-bit\.zip$' })
  if ($asset.Count -ne 1 -or $asset[0].digest -notmatch '^sha256:([a-fA-F0-9]{64})$') { throw 'No se encontro MinGit x64 con digest oficial' }
  $sha = $Matches[1]
  $zip = Join-Path $root ('cache\' + $asset[0].name)
  Download $asset[0].browser_download_url $zip $sha
  InstallZip $zip $gitDir 'cmd\git.exe'
 }
 $env:PATH = "$gitDir\cmd;$env:PATH"
 $env:GIT_TERMINAL_PROMPT = '0'
 $env:GIT_CONFIG_NOSYSTEM = '1'
 $env:GIT_CONFIG_GLOBAL = Join-Path $root 'cache\gitconfig'
 $src = Join-Path $root 'source\repo'
 if (!(Test-Path (Join-Path $src '.git'))) {
  if ($Offline) { throw 'Repositorio no disponible sin Internet' }
  Run $git @('clone','--no-checkout',$repo,$src)
 }
 if (!$Ref) { $Ref = Read-Host 'Rama, etiqueta o PR (ej. main, v2.5.0, pr/10)' }
 if (!$Ref) { $Ref = 'main' }
 if ($Ref -match '^pr/([1-9][0-9]*)$') { $remote = "refs/pull/$($Matches[1])/head" }
 elseif ($Ref -match '^v[0-9]+\.[0-9]+\.[0-9]+$') { $remote = "refs/tags/$Ref" }
 elseif ($Ref -match '^[a-zA-Z0-9][a-zA-Z0-9._/-]*$') { $remote = "refs/heads/$Ref" }
 else { throw 'Referencia invalida' }
 Push-Location $src
 try {
  Run $git @('check-ref-format',$remote)
  $local = "refs/builder/$remote"
  if (!$Offline) { Run $git @('fetch','--no-tags',$repo,"+$($remote):$local") }
  $commit = (& $git rev-parse --verify "$local^{commit}")
  if ($LASTEXITCODE -ne 0) { throw 'Referencia no disponible' }
  $commit = $commit.Trim()
  $work = Join-Path $root ('work\' + [guid]::NewGuid().ToString())
  Run $git @('worktree','add','--detach',$work,$commit)
  try {
   Push-Location $work
   try {
    $goLine = Get-Content go.mod | Where-Object { $_ -match '^go\s+([0-9]+\.[0-9]+(?:\.[0-9]+)?)$' } | Select-Object -First 1
    if (!$goLine -or $goLine -notmatch '^go\s+([0-9]+\.[0-9]+(?:\.[0-9]+)?)$') { throw 'Version Go no identificada' }
    $version = $Matches[1]
    if ($version -match '^\d+\.\d+$') { $version += '.0' }
    $goDir = Join-Path $root "tools\go-$version"
    $go = Join-Path $goDir 'go\bin\go.exe'
    if (!(Test-Path $go)) {
     if ($Offline) { throw "Go $version no instalado" }
     $versions = Invoke-RestMethod 'https://go.dev/dl/?mode=json&include=all'
     $asset = @($versions | Where-Object { $_.version -eq "go$version" } | ForEach-Object { $_.files } | Where-Object { $_.os -eq 'windows' -and $_.arch -eq 'amd64' -and $_.kind -eq 'archive' })
     if ($asset.Count -ne 1) { throw 'ZIP oficial Go no encontrado' }
     $zip = Join-Path $root ('cache\' + $asset[0].filename)
     Download ("https://go.dev/dl/" + $asset[0].filename) $zip $asset[0].sha256
     InstallZip $zip $goDir 'go\bin\go.exe'
    }
    $env:GOROOT = Join-Path $goDir 'go'
    $env:GOPATH = Join-Path $root 'cache\gopath'
    $env:GOMODCACHE = Join-Path $root 'cache\modules'
    $env:GOCACHE = Join-Path $root 'cache\build'
    $env:GOBIN = Join-Path $root 'tools\bin'
    $env:GOENV = 'off'
    $env:GOTOOLCHAIN = 'local'
    $env:GOFLAGS = '-mod=readonly'
    $env:CGO_ENABLED = '0'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    if ($Offline) { $env:GOPROXY = 'off'; $env:GOSUMDB = 'off' }
    $env:GOFLAGS = ''
    Run $go @('mod','tidy')
    Run $go @('mod','download')
    Run $go @('mod','verify')
    $env:GOFLAGS = '-mod=readonly'
    Run $go @('test','./...')
    $line = Get-Content main_windows.go | Where-Object { $_ -match 'var appVersion = "v(\d+\.\d+\.\d+)' } | Select-Object -First 1
    if (!$line -or $line -notmatch 'var appVersion = "v(\d+\.\d+\.\d+)') { throw 'Version de aplicacion no identificada' }
    $app = $Matches[1]
    if ($remote -match '^refs/tags/v(\d+\.\d+\.\d+)$') { $app = $Matches[1] }
    $label = "v$app-local-$($commit.Substring(0,8))"
    $title = "v$app Local"
    Run $go @('install','github.com/tc-hib/go-winres@v0.3.3')
    Run (Join-Path $env:GOBIN 'go-winres.exe') @('simply','--icon','assets/app.ico','--product-name','RED-TS Updater GO','--file-description','Actualizador de horarios e itinerarios RED-TS','--file-version',"$app.0",'--product-version',"$app.0")
    $exeName = "RED-TS-Updater-$label.exe"
    Run $go @('build','-trimpath','-ldflags',"-H=windowsgui -X 'main.appVersion=$title'",'-o',$exeName,'.')
    $info = (Get-Item $exeName).VersionInfo
    if ($info.FileVersion -ne "$app.0" -or $info.ProductVersion -ne "$app.0") { throw 'Metadatos de version incorrectos' }
    if (!$SkipSmoke) {
     $env:REDTS_SMOKE_EXE = (Resolve-Path $exeName).Path
     $env:REDTS_EXPECT_VERSION = $title
     Run $go @('test','-count=1','-timeout=4m','-run','^TestPortable(C0[13]|CriticalPO)$','-v','.')
    }
    $hash = (Get-FileHash $exeName -Algorithm SHA256).Hash.ToLowerInvariant()
    "$hash  $exeName" | Set-Content SHA256SUMS.txt -Encoding ascii
    $package = "RED-TS-Updater-GO-$label-win-x64.zip"
    Compress-Archive -LiteralPath @($exeName,'SHA256SUMS.txt','LICENSE','AI-ASSISTANCE.md','assets/ai-label_banner-assisted-by-ai_es.svg') -DestinationPath $package
    $hash = (Get-FileHash $package -Algorithm SHA256).Hash.ToLowerInvariant()
    "$hash  $package" | Set-Content "$package.sha256" -Encoding ascii
    $dest = Join-Path $root ("dist\" + $label + "-" + (Get-Date -Format 'yyyyMMdd-HHmmss'))
    New-Item -ItemType Directory $dest | Out-Null
    Copy-Item -LiteralPath @($exeName,$package,"$package.sha256",'SHA256SUMS.txt') -Destination $dest
    Write-Host "Compilacion local: $commit"
    Write-Host "Resultados: $dest"
    Start-Process explorer.exe -ArgumentList ('"' + $dest + '"')
   } finally { Pop-Location }
  } finally {
   # Remove only the unique worktree created by this invocation.
   # Avoid Git for Windows interactive directory deletion retries.
   try {
    for ($attempt = 0; $attempt -lt 5 -and (Test-Path -LiteralPath $work); $attempt++) {
     try { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction Stop }
     catch { Start-Sleep -Milliseconds 750 }
    }
    if (Test-Path -LiteralPath $work) {
     Write-Warning "Limpieza temporal pendiente: $work"
    } else {
     & $git worktree prune --expire now
     if ($LASTEXITCODE -ne 0) { Write-Warning 'No se pudo limpiar el registro de worktrees' }
    }
   } catch {
    Write-Warning "Limpieza temporal pendiente: $work"
   }
  }
 } finally { Pop-Location }
} finally { Stop-Transcript | Out-Null }
) { $SkipSmoke = $true }
  }
 }
}
if ($Offline) { Write-Host 'Modo sin conexion: se requiere una referencia previamente descargada.' }
if ($SkipSmoke) { Write-Host 'Modo rapido: se omiten las pruebas del EXE.' }
else { Write-Host 'Las pruebas del EXE abriran y cerraran varias ventanas automaticamente.' }
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$root = $PSScriptRoot
$repo = 'https://github.com/xDraker/RED-TS-Updater-GO.git'
foreach ($name in @('tools','cache','source','dist','logs','work')) {
 New-Item -ItemType Directory -Force (Join-Path $root $name) | Out-Null
}
function Run([string]$exe, [string[]]$arguments) {
 & $exe @arguments
 if ($LASTEXITCODE -ne 0) { throw "$exe fallo con codigo $LASTEXITCODE" }
}
function Download([string]$url,[string]$file,[string]$sha) {
 if ($sha -notmatch '^[a-fA-F0-9]{64}$') { throw 'SHA256 oficial no disponible' }
 if (!(Test-Path $file) -or (Get-FileHash $file -Algorithm SHA256).Hash -ne $sha) {
  if ($Offline) { throw "Descarga no disponible sin Internet: $file" }
  Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile "$file.part"
  if ((Get-FileHash "$file.part" -Algorithm SHA256).Hash -ne $sha) { Remove-Item "$file.part"; throw 'SHA256 incorrecto' }
  Move-Item "$file.part" $file -Force
 }
}
function InstallZip([string]$zip,[string]$target,[string]$relative) {
 $temp = "$target.install"
 if (Test-Path $temp) { Remove-Item $temp -Recurse -Force }
 Expand-Archive -LiteralPath $zip -DestinationPath $temp
 if (!(Test-Path (Join-Path $temp $relative))) { throw 'ZIP de herramientas invalido' }
 if (Test-Path $target) { Remove-Item $target -Recurse -Force }
 Move-Item $temp $target
}
$log = Join-Path $root ("logs\build-" + (Get-Date -Format 'yyyyMMdd-HHmmss') + ".txt")
Start-Transcript -Path $log | Out-Null
try {
 $gitDir = Join-Path $root 'tools\git'
 $git = Join-Path $gitDir 'cmd\git.exe'
 if (!(Test-Path $git)) {
  if ($Offline) { throw 'MinGit no instalado' }
  $release = Invoke-RestMethod 'https://api.github.com/repos/git-for-windows/git/releases/latest'
  $asset = @($release.assets | Where-Object { $_.name -match '^MinGit-[0-9.]+-64-bit\.zip$' })
  if ($asset.Count -ne 1 -or $asset[0].digest -notmatch '^sha256:([a-fA-F0-9]{64})$') { throw 'No se encontro MinGit x64 con digest oficial' }
  $sha = $Matches[1]
  $zip = Join-Path $root ('cache\' + $asset[0].name)
  Download $asset[0].browser_download_url $zip $sha
  InstallZip $zip $gitDir 'cmd\git.exe'
 }
 $env:PATH = "$gitDir\cmd;$env:PATH"
 $env:GIT_TERMINAL_PROMPT = '0'
 $env:GIT_CONFIG_NOSYSTEM = '1'
 $env:GIT_CONFIG_GLOBAL = Join-Path $root 'cache\gitconfig'
 $src = Join-Path $root 'source\repo'
 if (!(Test-Path (Join-Path $src '.git'))) {
  if ($Offline) { throw 'Repositorio no disponible sin Internet' }
  Run $git @('clone','--no-checkout',$repo,$src)
 }
 if (!$Ref) { $Ref = Read-Host 'Rama, etiqueta o PR (ej. main, v2.5.0, pr/10)' }
 if (!$Ref) { $Ref = 'main' }
 if ($Ref -match '^pr/([1-9][0-9]*)$') { $remote = "refs/pull/$($Matches[1])/head" }
 elseif ($Ref -match '^v[0-9]+\.[0-9]+\.[0-9]+$') { $remote = "refs/tags/$Ref" }
 elseif ($Ref -match '^[a-zA-Z0-9][a-zA-Z0-9._/-]*$') { $remote = "refs/heads/$Ref" }
 else { throw 'Referencia invalida' }
 Push-Location $src
 try {
  Run $git @('check-ref-format',$remote)
  $local = "refs/builder/$remote"
  if (!$Offline) { Run $git @('fetch','--no-tags',$repo,"+$($remote):$local") }
  $commit = (& $git rev-parse --verify "$local^{commit}")
  if ($LASTEXITCODE -ne 0) { throw 'Referencia no disponible' }
  $commit = $commit.Trim()
  $work = Join-Path $root ('work\' + [guid]::NewGuid().ToString())
  Run $git @('worktree','add','--detach',$work,$commit)
  try {
   Push-Location $work
   try {
    $goLine = Get-Content go.mod | Where-Object { $_ -match '^go\s+([0-9]+\.[0-9]+(?:\.[0-9]+)?)$' } | Select-Object -First 1
    if (!$goLine -or $goLine -notmatch '^go\s+([0-9]+\.[0-9]+(?:\.[0-9]+)?)$') { throw 'Version Go no identificada' }
    $version = $Matches[1]
    if ($version -match '^\d+\.\d+$') { $version += '.0' }
    $goDir = Join-Path $root "tools\go-$version"
    $go = Join-Path $goDir 'go\bin\go.exe'
    if (!(Test-Path $go)) {
     if ($Offline) { throw "Go $version no instalado" }
     $versions = Invoke-RestMethod 'https://go.dev/dl/?mode=json&include=all'
     $asset = @($versions | Where-Object { $_.version -eq "go$version" } | ForEach-Object { $_.files } | Where-Object { $_.os -eq 'windows' -and $_.arch -eq 'amd64' -and $_.kind -eq 'archive' })
     if ($asset.Count -ne 1) { throw 'ZIP oficial Go no encontrado' }
     $zip = Join-Path $root ('cache\' + $asset[0].filename)
     Download ("https://go.dev/dl/" + $asset[0].filename) $zip $asset[0].sha256
     InstallZip $zip $goDir 'go\bin\go.exe'
    }
    $env:GOROOT = Join-Path $goDir 'go'
    $env:GOPATH = Join-Path $root 'cache\gopath'
    $env:GOMODCACHE = Join-Path $root 'cache\modules'
    $env:GOCACHE = Join-Path $root 'cache\build'
    $env:GOBIN = Join-Path $root 'tools\bin'
    $env:GOENV = 'off'
    $env:GOTOOLCHAIN = 'local'
    $env:GOFLAGS = '-mod=readonly'
    $env:CGO_ENABLED = '0'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    if ($Offline) { $env:GOPROXY = 'off'; $env:GOSUMDB = 'off' }
    $env:GOFLAGS = ''
    Run $go @('mod','tidy')
    Run $go @('mod','download')
    Run $go @('mod','verify')
    $env:GOFLAGS = '-mod=readonly'
    Run $go @('test','./...')
    $line = Get-Content main_windows.go | Where-Object { $_ -match 'var appVersion = "v(\d+\.\d+\.\d+)' } | Select-Object -First 1
    if (!$line -or $line -notmatch 'var appVersion = "v(\d+\.\d+\.\d+)') { throw 'Version de aplicacion no identificada' }
    $app = $Matches[1]
    if ($remote -match '^refs/tags/v(\d+\.\d+\.\d+)$') { $app = $Matches[1] }
    $label = "v$app-local-$($commit.Substring(0,8))"
    $title = "v$app Local"
    Run $go @('install','github.com/tc-hib/go-winres@v0.3.3')
    Run (Join-Path $env:GOBIN 'go-winres.exe') @('simply','--icon','assets/app.ico','--product-name','RED-TS Updater GO','--file-description','Actualizador de horarios e itinerarios RED-TS','--file-version',"$app.0",'--product-version',"$app.0")
    $exeName = "RED-TS-Updater-$label.exe"
    Run $go @('build','-trimpath','-ldflags',"-H=windowsgui -X 'main.appVersion=$title'",'-o',$exeName,'.')
    $info = (Get-Item $exeName).VersionInfo
    if ($info.FileVersion -ne "$app.0" -or $info.ProductVersion -ne "$app.0") { throw 'Metadatos de version incorrectos' }
    if (!$SkipSmoke) {
     $env:REDTS_SMOKE_EXE = (Resolve-Path $exeName).Path
     $env:REDTS_EXPECT_VERSION = $title
     Run $go @('test','-count=1','-timeout=4m','-run','^TestPortable(C0[13]|CriticalPO)$','-v','.')
    }
    $hash = (Get-FileHash $exeName -Algorithm SHA256).Hash.ToLowerInvariant()
    "$hash  $exeName" | Set-Content SHA256SUMS.txt -Encoding ascii
    $package = "RED-TS-Updater-GO-$label-win-x64.zip"
    Compress-Archive -LiteralPath @($exeName,'SHA256SUMS.txt','LICENSE','AI-ASSISTANCE.md','assets/ai-label_banner-assisted-by-ai_es.svg') -DestinationPath $package
    $hash = (Get-FileHash $package -Algorithm SHA256).Hash.ToLowerInvariant()
    "$hash  $package" | Set-Content "$package.sha256" -Encoding ascii
    $dest = Join-Path $root ("dist\" + $label + "-" + (Get-Date -Format 'yyyyMMdd-HHmmss'))
    New-Item -ItemType Directory $dest | Out-Null
    Copy-Item -LiteralPath @($exeName,$package,"$package.sha256",'SHA256SUMS.txt') -Destination $dest
    Write-Host "Compilacion local: $commit"
    Write-Host "Resultados: $dest"
    Start-Process explorer.exe -ArgumentList ('"' + $dest + '"')
   } finally { Pop-Location }
  } finally {
   # Remove only the unique worktree created by this invocation.
   # Avoid Git for Windows interactive directory deletion retries.
   try {
    for ($attempt = 0; $attempt -lt 5 -and (Test-Path -LiteralPath $work); $attempt++) {
     try { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction Stop }
     catch { Start-Sleep -Milliseconds 750 }
    }
    if (Test-Path -LiteralPath $work) {
     Write-Warning "Limpieza temporal pendiente: $work"
    } else {
     & $git worktree prune --expire now
     if ($LASTEXITCODE -ne 0) { Write-Warning 'No se pudo limpiar el registro de worktrees' }
    }
   } catch {
    Write-Warning "Limpieza temporal pendiente: $work"
   }
  }
 } finally { Pop-Location }
} finally { Stop-Transcript | Out-Null }
