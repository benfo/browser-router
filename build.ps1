# Usage:
#   .\build.ps1           - build into .\dist
#   .\build.ps1 install   - build, then update the installed copy (same folder as install.ps1)

param([ValidateSet("", "install")][string]$target = "")

$ErrorActionPreference = "Stop"

$outDir = Join-Path $PSScriptRoot "dist"
$installDir = Join-Path $env:LOCALAPPDATA "Programs\browser-router"
$binaries = "browser-router-open.exe", "browser-router.exe"

Push-Location $PSScriptRoot
try {
    # windowsgui handler - registered as the OS default browser, no console flash
    go build -tags handler -ldflags="-s -w -H windowsgui" -o "$outDir\browser-router-open.exe" .
    if ($LASTEXITCODE -ne 0) { throw "Handler build failed" }

    # CLI tool - console app, all interactive commands
    go build -ldflags="-s -w" -o "$outDir\browser-router.exe" .
    if ($LASTEXITCODE -ne 0) { throw "CLI build failed" }
} finally {
    Pop-Location
}
Write-Host "Built $($binaries -join ' + ') in $outDir"

if ($target -eq "install") {
    New-Item -ItemType Directory -Force $installDir | Out-Null
    foreach ($name in $binaries) {
        Copy-Item (Join-Path $outDir $name) $installDir -Force
    }
    Write-Host "Installed to $installDir"
}
