$ErrorActionPreference = "Stop"
$env:CGO_ENABLED = "0"

Write-Host "Gerando icones e recursos do Vylt..." -ForegroundColor Cyan
go run ./cmd/genicon
if (Get-Command windres -ErrorAction SilentlyContinue) {
    windres --preprocessor="gcc -E -xc-header -DRC_INVOKED" -i vylt.rc -O coff -o rsrc_windows_amd64.syso
}

Write-Host "Compilando Vylt.exe (Go nativo, sem janela de console)..." -ForegroundColor Cyan
go build -trimpath -ldflags="-H=windowsgui -s -w" -o "Vylt.exe" .

$item = Get-Item "Vylt.exe"
Write-Host ("Pronto! {0} ({1:N2} MB)" -f $item.FullName, ($item.Length / 1MB)) -ForegroundColor Green
