param(
    [string]$Version = "1.8.0"
)

$ErrorActionPreference = "Stop"
$env:CGO_ENABLED = "0"
$cleanVer = $Version.TrimStart('v')

Write-Host "Gerando icones e recursos do Vylt..." -ForegroundColor Cyan
go run ./cmd/genicon
if ($LASTEXITCODE -ne 0) { throw "cmd/genicon failed with exit code $LASTEXITCODE" }

$windres = Get-Command windres -ErrorAction SilentlyContinue
if (-not $windres -and (Test-Path "C:\msys64\mingw64\bin\windres.exe")) {
    $env:PATH = "C:\msys64\mingw64\bin;$env:PATH"
    $windres = Get-Command windres -ErrorAction SilentlyContinue
}
if ($windres) {
    windres --preprocessor="gcc -E -xc-header -DRC_INVOKED" -i vylt.rc -O coff -o rsrc_windows_amd64.syso
    if ($LASTEXITCODE -ne 0) { throw "windres failed with exit code $LASTEXITCODE" }
} else {
    Write-Warning "windres not found; building without embedded icon resource"
}

Write-Host "Compilando Vylt.exe v$cleanVer (Go nativo, sem janela de console)..." -ForegroundColor Cyan
go build -trimpath -ldflags="-H=windowsgui -s -w -X vylt/internal/updater.CurrentVersion=$cleanVer" -o "Vylt.exe" .
if ($LASTEXITCODE -ne 0) { throw "go build failed with exit code $LASTEXITCODE" }

$hash = (Get-FileHash -Algorithm SHA256 "Vylt.exe").Hash.ToLower()
"$hash  Vylt.exe" | Set-Content -Encoding ASCII "Vylt.exe.sha256"

$item = Get-Item "Vylt.exe"
Write-Host ("Pronto! {0} ({1:N2} MB)" -f $item.FullName, ($item.Length / 1MB)) -ForegroundColor Green
Write-Host ("SHA256: {0}" -f $hash) -ForegroundColor DarkGray
