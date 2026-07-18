$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
wails build -platform windows/amd64
$bin = Join-Path (Get-Location) "build\bin"
if (Test-Path ".\bin\rg.exe") {
  Copy-Item ".\bin\rg.exe" (Join-Path $bin "rg.exe") -Force
}
Write-Host "Built:" (Join-Path $bin "Codex.exe")
Write-Host ""
Write-Host "To also produce an NSIS installer (requires nsis on PATH):"
Write-Host "  wails build -platform windows/amd64 -nsis"
Write-Host "  then copy .\bin\rg.exe into the installed directory alongside Codex.exe."

# Optional runtime assets (OCR model, etc.)
$assetsSrc = Join-Path (Get-Location) "assets"
if (Test-Path $assetsSrc) {
  $assetsDst = Join-Path $bin "assets"
  New-Item -ItemType Directory -Force -Path $assetsDst | Out-Null
  Copy-Item (Join-Path $assetsSrc "*") $assetsDst -Force -ErrorAction SilentlyContinue
  Write-Host "Copied assets -> $assetsDst"
}
