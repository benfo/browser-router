# Installs the latest browser-router release on Windows.
#   irm https://raw.githubusercontent.com/benfo/browser-router/main/install.ps1 | iex

$ErrorActionPreference = "Stop"

$repo = "benfo/browser-router"
$installDir = Join-Path $env:LOCALAPPDATA "Programs\browser-router"
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }

$release = Invoke-RestMethod "https://api.github.com/repos/$repo/releases/latest"
$asset = $release.assets | Where-Object { $_.name -eq "browser-router_windows_$arch.zip" }
if (-not $asset) { throw "No windows/$arch build found in release $($release.tag_name)" }

$checksums = $release.assets | Where-Object { $_.name -eq "checksums.txt" }
if (-not $checksums) { throw "Release $($release.tag_name) has no checksums.txt, so the download can't be checked. Nothing was installed." }

$zip = Join-Path $env:TEMP $asset.name
$sums = Join-Path $env:TEMP "browser-router_checksums.txt"
try {
    Invoke-WebRequest $asset.browser_download_url -OutFile $zip -UseBasicParsing
    Invoke-WebRequest $checksums.browser_download_url -OutFile $sums -UseBasicParsing

    # Each line is "<sha256>  <file name>"
    $expected = Get-Content $sums | ForEach-Object {
        $hash, $name = $_.Trim() -split "\s+", 2
        if ($name -eq $asset.name) { $hash }
    } | Select-Object -First 1
    if (-not $expected) { throw "checksums.txt in release $($release.tag_name) doesn't list $($asset.name), so the download can't be checked. Nothing was installed." }
    if ((Get-FileHash $zip -Algorithm SHA256).Hash -ne $expected) {
        throw "$($asset.name) doesn't match its checksum, so the download is probably damaged. Nothing was installed. Run the script again to retry."
    }

    New-Item -ItemType Directory -Force $installDir | Out-Null
    Expand-Archive $zip -DestinationPath $installDir -Force
} finally {
    Remove-Item $zip, $sums -ErrorAction SilentlyContinue
}

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if (($userPath -split ";") -notcontains $installDir) {
    [Environment]::SetEnvironmentVariable("Path", "$userPath;$installDir", "User")
    Write-Host "Added $installDir to your user PATH (restart your terminal)"
}

Write-Host "Installed browser-router $($release.tag_name) to $installDir"
Write-Host "Run 'browser-router register' to set it as your default browser"
