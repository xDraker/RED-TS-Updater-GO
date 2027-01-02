param(
  [string] $EventName = $env:GITHUB_EVENT_NAME,
  [string] $RefType = $env:GITHUB_REF_TYPE,
  [string] $RefName = $env:GITHUB_REF_NAME,
  [switch] $SelfTest,
  [switch] $Publish251
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $false

function Resolve-Package([string]$event, [string]$type, [string]$ref, [bool]$publish251 = $false) {
  $label = 'v2.5.1-dev'
  $appVersion = 'v2.5.1 Dev'
  $windowsVersion = '2.5.1.0'
  $commit = git rev-parse HEAD
  if ($LASTEXITCODE -ne 0) { throw 'No se pudo identificar el commit' }
  if ($publish251) {
    if ($event -ne 'workflow_dispatch' -or $type -ne 'branch' -or $ref -ne 'main') {
      throw 'Publicación manual v2.5.1 exclusiva de main'
    }
    $label = 'v2.5.1'
    $appVersion = $label
    $windowsVersion = '2.5.1.0'
  } elseif ($type -eq 'tag' -and $event -eq 'push') {
    $label = $ref
    if ($label -cnotmatch '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\z') {
      throw "Etiqueta de versión inválida: $label"
    }
    foreach ($part in @($Matches[1], $Matches[2], $Matches[3])) {
      if ($part.Length -gt 5 -or [int]$part -gt 65535) { throw 'Versión fuera del rango de Windows' }
    }
    $appVersion = $label
    $windowsVersion = "$($label.Substring(1)).0"
    git merge-base --is-ancestor HEAD refs/remotes/origin/main
    if ($LASTEXITCODE -ne 0) { throw 'La etiqueta debe apuntar a un commit de main' }
  }
  @{
    artifact = 'RED-TS-Updater'
    executable = 'RED-TS-Updater.exe'
    package = 'RED-TS-Updater.zip'
    app_version = $appVersion
    windows_version = $windowsVersion
    commit = $commit
  }
}

function Invoke-GitFixture([string[]]$gitArgs) {
  git @gitArgs
  if ($LASTEXITCODE -ne 0) { throw "Error preparando repositorio de prueba: git $gitArgs" }
}

function Assert-FixedNames($package) {
  if ($package.artifact -cne 'RED-TS-Updater' -or
      $package.executable -cne 'RED-TS-Updater.exe' -or
      $package.package -cne 'RED-TS-Updater.zip') { throw 'Los nombres de distribución deben ser fijos' }
}

function Assert-Rejected([string]$ref, [string]$message) {
  try {
    $null = Resolve-Package 'push' 'tag' $ref
  } catch {
    if ($_.Exception.Message.Contains($message)) { return }
    throw
  }
  throw "Se aceptó inesperadamente la etiqueta $ref"
}

if ($SelfTest) {
  $fixture = Join-Path ([System.IO.Path]::GetTempPath()) ("redts-release-" + [guid]::NewGuid())
  New-Item -ItemType Directory -Path $fixture | Out-Null
  Push-Location $fixture
  try {
    Invoke-GitFixture @('init', '-q', '-b', 'main')
    Invoke-GitFixture @('config', 'user.name', 'Release Policy Test')
    Invoke-GitFixture @('config', 'user.email', 'release-test@example.invalid')
    Invoke-GitFixture @('commit', '-q', '--allow-empty', '-m', 'fixture main')
    Invoke-GitFixture @('update-ref', 'refs/remotes/origin/main', 'HEAD')
    Invoke-GitFixture @('tag', '-a', 'v3.14.159', '-m', 'annotated fixture')
    Invoke-GitFixture @('checkout', '-q', '--detach', 'v3.14.159')
    $stable = Resolve-Package 'push' 'tag' 'v3.14.159'
    Assert-FixedNames $stable
    if ($stable.app_version -cne 'v3.14.159' -or $stable.windows_version -ne '3.14.159.0' -or
        $stable.commit -ne (git rev-parse 'v3.14.159^{commit}')) { throw 'Metadatos incorrectos para etiqueta anotada' }
    foreach ($invalid in @('v3.14.159-preview', 'v03.14.159', 'V3.14.159', 'v3.14', 'v3.14.159+metadata')) {
      Assert-Rejected $invalid 'Etiqueta de versión inválida'
    }
    Assert-Rejected 'v65536.0.0' 'fuera del rango'
    $pr = Resolve-Package 'pull_request' 'branch' 'merge'
    $manual = Resolve-Package 'workflow_dispatch' 'tag' 'v3.14.159'
    $main = Resolve-Package 'push' 'branch' 'main'
    foreach ($candidate in @($pr, $manual, $main)) {
      Assert-FixedNames $candidate
      if ($candidate.windows_version -ne '2.5.1.0' -or $candidate.app_version -ne 'v2.5.1 Dev') {
        throw 'Metadatos incorrectos para compilación de desarrollo'
      }
    }
    $explicit = Resolve-Package 'workflow_dispatch' 'branch' 'main' $true
    Assert-FixedNames $explicit
    if ($explicit.app_version -cne 'v2.5.1' -or $explicit.windows_version -ne '2.5.1.0') { throw 'Metadatos manuales incorrectos' }
    $rejected = $false
    try { $null = Resolve-Package 'workflow_dispatch' 'branch' 'off-main' $true } catch { $rejected = $_.Exception.Message.Contains('exclusiva de main') }
    if (!$rejected) { throw 'Publicación manual fuera de main' }
    Invoke-GitFixture @('checkout', '-q', '-b', 'off-main')
    Invoke-GitFixture @('commit', '-q', '--allow-empty', '-m', 'fixture fuera de main')
    Invoke-GitFixture @('tag', 'v4.0.0')
    Assert-Rejected 'v4.0.0' 'commit de main'
    Write-Host 'Política comprobada: nombres fijos y versiones internas (estable, PR, main y manual), etiquetas inválidas, rango y etiqueta fuera de main.'
  } finally {
    Pop-Location
    Remove-Item -LiteralPath $fixture -Recurse -Force
  }
} else {
  $package = Resolve-Package $EventName $RefType $RefName $Publish251.IsPresent
  $package.GetEnumerator() | ForEach-Object { "$($_.Key)=$($_.Value)" } >> $env:GITHUB_OUTPUT
}

# A rejected off-main fixture intentionally leaves git exit code 1.
# Reaching here means every assertion succeeded.
exit 0
