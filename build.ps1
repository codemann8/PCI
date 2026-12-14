# Builds PCI for Windows and writes ..\PCI.exe (C:\Programs\PCI\PCI.exe).
#   .\build.ps1            vet + build
#   .\build.ps1 -Test      vet + test + build
#   .\build.ps1 -Version 1.0.0.1   (default: the VERSION file, 1.0.0.0)
param(
    [string]$Version = "",
    [switch]$Test
)

Set-Location $PSScriptRoot

function Check($what) {
    if ($LASTEXITCODE -ne 0) {
        Write-Host "$what failed ($LASTEXITCODE)" -ForegroundColor Red
        exit $LASTEXITCODE
    }
}

if (-not $Version) {
    if (Test-Path VERSION) { $Version = (Get-Content VERSION -Raw).Trim() }
    if (-not $Version) { $Version = "1.0.0.0" }
}

# Fyne needs cgo and a MinGW-w64 gcc. Use MSYS2's mingw64 (or ucrt64)
# when CC is not already set. This only changes this script's environment.
if (-not $env:CC) {
    foreach ($dir in @("C:\msys64\mingw64\bin", "C:\msys64\ucrt64\bin")) {
        if (Test-Path (Join-Path $dir "gcc.exe")) {
            $env:PATH = "$dir;$env:PATH"
            $env:CC = Join-Path $dir "gcc.exe"
            break
        }
    }
}
$env:CGO_ENABLED = "1"
Write-Host "go: $(go version)  CC: $env:CC  version: $Version"

go vet ./...
Check "go vet"

if ($Test) {
    go test ./...
    Check "go test"
}

$out = Join-Path (Split-Path $PSScriptRoot -Parent) "PCI.exe"
go build -trimpath -ldflags "-H=windowsgui -s -w -X main.version=$Version" -o $out ./cmd/pci
Check "go build"
Write-Host "built $out"
