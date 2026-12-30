param(
    [string]$Version = "1.8.0",
    [switch]$SkipExeBuild,
    [string]$OutFile = ""
)

$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $repoRoot
try {
    $cleanVer = $Version.TrimStart('v')
    if ($cleanVer -notmatch '^\d+\.\d+\.\d+(\.\d+)?$') {
        throw "Invalid MSI version '$Version'. Expected semantic version like 1.1.0"
    }

    if (-not $OutFile) {
        $OutFile = Join-Path $repoRoot "Vylt-Setup.msi"
    } elseif (-not [System.IO.Path]::IsPathRooted($OutFile)) {
        $OutFile = Join-Path $repoRoot $OutFile
    }

    $exePath = Join-Path $repoRoot "Vylt.exe"
    if (-not $SkipExeBuild -or -not (Test-Path $exePath)) {
        Write-Host "Building Vylt.exe ($cleanVer)..." -ForegroundColor Cyan
        $env:CGO_ENABLED = "0"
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
        }
        go build -trimpath -ldflags="-H=windowsgui -s -w -X vylt/internal/updater.CurrentVersion=$cleanVer" -o $exePath .
        if ($LASTEXITCODE -ne 0) { throw "go build failed with exit code $LASTEXITCODE" }
        $exeHash = (Get-FileHash -Algorithm SHA256 $exePath).Hash.ToLower()
        "$exeHash  Vylt.exe" | Set-Content -Encoding ASCII "$exePath.sha256"
    }

    $wixVer = "6.0.2"
    $toolsDir = Join-Path $repoRoot ".tools\wix-$wixVer"
    $uiExtDll = Join-Path $toolsDir "ui\wixext6\WixToolset.UI.wixext.dll"
    $utilExtDll = Join-Path $toolsDir "util\wixext6\WixToolset.Util.wixext.dll"
    $wixDll = Join-Path $toolsDir "cli\tools\net8.0\any\wix.dll"

    function Download-NuGetPkg {
        param([string]$PkgId, [string]$PkgVer, [string]$DestDir)
        if (Test-Path $DestDir) { return }
        New-Item -ItemType Directory -Force -Path $DestDir | Out-Null
        $idLower = $PkgId.ToLowerInvariant()
        $url = "https://api.nuget.org/v3-flatcontainer/$idLower/$PkgVer/$idLower.$PkgVer.nupkg"
        $zipPath = Join-Path $env:TEMP "$idLower.$PkgVer.zip"
        Write-Host "Downloading $PkgId $PkgVer..." -ForegroundColor Cyan
        Invoke-WebRequest -Uri $url -OutFile $zipPath -UseBasicParsing
        Expand-Archive -Path $zipPath -DestinationPath $DestDir -Force
        Remove-Item $zipPath -Force -ErrorAction SilentlyContinue
    }

    $wixCmd = Get-Command wix -ErrorAction SilentlyContinue
    $useLocalWix = $false
    if ($wixCmd) {
        $globalWixVer = (& wix --version 2>$null | Out-String).Trim()
        if ($LASTEXITCODE -ne 0 -or $globalWixVer -notmatch '^6\.') {
            Write-Host "Global wix ('$globalWixVer') is not v6; using portable WiX $wixVer..." -ForegroundColor Yellow
            $useLocalWix = $true
        }
    } else {
        $useLocalWix = $true
    }
    if ($useLocalWix) {
        Download-NuGetPkg -PkgId "wix" -PkgVer $wixVer -DestDir (Join-Path $toolsDir "cli")
    }
    Download-NuGetPkg -PkgId "WixToolset.UI.wixext" -PkgVer $wixVer -DestDir (Join-Path $toolsDir "ui")
    Download-NuGetPkg -PkgId "WixToolset.Util.wixext" -PkgVer $wixVer -DestDir (Join-Path $toolsDir "util")

    if (-not (Test-Path $wixDll)) {
        $wixDll = (Get-ChildItem -Path (Join-Path $toolsDir "cli") -Recurse -Filter "wix.dll" -ErrorAction SilentlyContinue | Select-Object -First 1).FullName
    }
    if (-not (Test-Path $uiExtDll)) {
        $uiExtDll = (Get-ChildItem -Path (Join-Path $toolsDir "ui") -Recurse -Filter "WixToolset.UI.wixext.dll" | Select-Object -First 1).FullName
    }
    if (-not (Test-Path $utilExtDll)) {
        $utilExtDll = (Get-ChildItem -Path (Join-Path $toolsDir "util") -Recurse -Filter "WixToolset.Util.wixext.dll" | Select-Object -First 1).FullName
    }

    $wxsPath = Join-Path $PSScriptRoot "vylt.wxs"
    $iconPath = Join-Path $repoRoot "assets\vylt.ico"
    $licenseRtf = Join-Path $PSScriptRoot "License.rtf"

    $wixArgs = @(
        "build", $wxsPath,
        "-arch", "x64",
        "-ext", $uiExtDll,
        "-ext", $utilExtDll,
        "-d", "ProductVersion=$cleanVer",
        "-d", "ExePath=$exePath",
        "-d", "IconPath=$iconPath",
        "-d", "LicenseRtf=$licenseRtf",
        "-o", $OutFile
    )

    Write-Host "Compiling MSI installer ($OutFile)..." -ForegroundColor Cyan
    if ($useLocalWix) {
        & dotnet --roll-forward Major $wixDll @wixArgs
    } else {
        & wix @wixArgs
    }
    if ($LASTEXITCODE -ne 0) {
        throw "WiX MSI build failed with exit code $LASTEXITCODE"
    }

    $hash = (Get-FileHash -Algorithm SHA256 $OutFile).Hash.ToLower()
    $outName = Split-Path -Leaf $OutFile
    "$hash  $outName" | Set-Content -Encoding ASCII "$OutFile.sha256"

    $item = Get-Item $OutFile
    Write-Host ("Ready! {0} ({1:N2} MB)" -f $item.FullName, ($item.Length / 1MB)) -ForegroundColor Green
    Write-Host ("SHA256: {0}" -f $hash) -ForegroundColor DarkGray
} finally {
    Pop-Location
}
