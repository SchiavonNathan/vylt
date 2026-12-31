param(
    [string]$Version = "1.9.0",
    [ValidateSet("x64", "arm64", "both")]
    [string]$Arch = "x64",
    [string]$PackageName = "SchiavonNathan.Vylt",
    [string]$Publisher = "CN=SchiavonNathan",
    [string]$PublisherDisplayName = "Nathan Schiavon",
    [string]$OutDir = "dist\msix",
    [switch]$SelfSign,
    [string]$CertPath = "",
    [string]$CertPassword = ""
)

$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
Push-Location $repoRoot
try {
    # Normalize semantic version (e.g. 1.4.0 -> 1.4.0.0) required by MSIX AppxManifest
    $cleanVer = $Version.TrimStart('v')
    if ($cleanVer -match '^\d+\.\d+\.\d+$') {
        $msixVer = "$cleanVer.0"
        $shortVer = $cleanVer
    } elseif ($cleanVer -match '^(\d+\.\d+\.\d+)\.\d+$') {
        $msixVer = $cleanVer
        $shortVer = $Matches[1]
    } else {
        throw "Invalid Version '$Version'. Expected semantic version like 1.4.0 or 1.4.0.0"
    }

    # Locate latest Windows SDK packaging tools (makeappx.exe, makepri.exe, signtool.exe)
    $kitsBinRoot = "C:\Program Files (x86)\Windows Kits\10\bin"
    $sdkDir = Get-ChildItem $kitsBinRoot -Directory -ErrorAction SilentlyContinue |
        Where-Object { Test-Path (Join-Path $_.FullName "x64\makeappx.exe") } |
        Sort-Object Name -Descending |
        Select-Object -First 1

    if (-not $sdkDir) {
        throw "Windows 10/11 SDK packaging tools (makeappx.exe) not found under $kitsBinRoot. Install the Windows SDK."
    }
    $sdkTools = Join-Path $sdkDir.FullName "x64"
    $makeAppx = Join-Path $sdkTools "makeappx.exe"
    $makePri = Join-Path $sdkTools "makepri.exe"
    $signTool = Join-Path $sdkTools "signtool.exe"
    Write-Host "Using Windows SDK tools: $sdkTools" -ForegroundColor DarkGray

    # Refresh icons & all MSIX Store visual assets
    Write-Host "Generating Vylt icons and MSIX Store assets..." -ForegroundColor Cyan
    go run ./cmd/genicon
    if ($LASTEXITCODE -ne 0) { throw "cmd/genicon failed" }

    # Resolve output directory
    if (-not [System.IO.Path]::IsPathRooted($OutDir)) {
        $OutDir = Join-Path $repoRoot $OutDir
    }
    New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

    $manifestTemplate = Get-Content -Raw -Encoding UTF8 (Join-Path $PSScriptRoot "AppxManifest.xml")
    $assetsSrc = Join-Path $PSScriptRoot "Assets"

    $arches = if ($Arch -eq "both") { @("x64", "arm64") } else { @($Arch) }
    $builtMsix = @()

    foreach ($a in $arches) {
        $goArch = if ($a -eq "arm64") { "arm64" } else { "amd64" }
        $stageDir = Join-Path $env:TEMP ("vylt-msix-stage-" + $a + "-" + [guid]::NewGuid().ToString("N").Substring(0, 8))
        New-Item -ItemType Directory -Force -Path $stageDir | Out-Null

        try {
            Write-Host "Building Store-tagged Vylt.exe ($a / GOARCH=$goArch, v$shortVer)..." -ForegroundColor Cyan
            $env:CGO_ENABLED = "0"
            $env:GOOS = "windows"
            $env:GOARCH = $goArch

            $exeOut = Join-Path $stageDir "Vylt.exe"
            go build -tags store -trimpath -ldflags="-H=windowsgui -s -w -X vylt/internal/updater.CurrentVersion=$shortVer" -o $exeOut .
            if ($LASTEXITCODE -ne 0) { throw "go build ($a) failed" }

            # Copy MSIX visual assets
            Copy-Item -Recurse -Force $assetsSrc (Join-Path $stageDir "Assets")

            # Stamp AppxManifest.xml using literal XML-escaped replacements
            $escapedPkgName = [System.Security.SecurityElement]::Escape($PackageName)
            $escapedPublisher = [System.Security.SecurityElement]::Escape($Publisher)
            $escapedPublisherDisplay = [System.Security.SecurityElement]::Escape($PublisherDisplayName)
            $escapedVersion = [System.Security.SecurityElement]::Escape($msixVer)
            $escapedArch = [System.Security.SecurityElement]::Escape($a)
            $manifestContent = $manifestTemplate.
                Replace('{{PACKAGE_NAME}}', $escapedPkgName).
                Replace('{{PUBLISHER}}', $escapedPublisher).
                Replace('{{PUBLISHER_DISPLAY}}', $escapedPublisherDisplay).
                Replace('{{VERSION}}', $escapedVersion).
                Replace('{{ARCH}}', $escapedArch)
            $manifestPath = Join-Path $stageDir "AppxManifest.xml"
            [System.IO.File]::WriteAllText($manifestPath, $manifestContent, [System.Text.UTF8Encoding]::new($false))

            # Generate single unified resources.pri so Windows resolves DPI scales & unplated taskbar icons
            if (Test-Path $makePri) {
                $priCfg = Join-Path $env:TEMP ("vylt-priconfig-" + $a + ".xml")
                $priOut = Join-Path $stageDir "resources.pri"
                & $makePri createconfig /cf $priCfg /dq en-US /o | Out-Null
                if ($LASTEXITCODE -ne 0) { throw "makepri createconfig failed" }
                # Disable split resource-pack PRI generation so all scales live cleanly in resources.pri
                $priXml = Get-Content -Raw -Encoding UTF8 $priCfg
                $priXml = [regex]::Replace($priXml, '<packaging>[\s\S]*?</packaging>', '')
                [System.IO.File]::WriteAllText($priCfg, $priXml, [System.Text.UTF8Encoding]::new($false))
                & $makePri new /pr $stageDir /cf $priCfg /mn $manifestPath /of $priOut /o | Out-Null
                Remove-Item $priCfg -Force -ErrorAction SilentlyContinue
                if ($LASTEXITCODE -ne 0) { throw "makepri new failed" }
            }

            $msixOut = Join-Path $OutDir "Vylt-$shortVer-$a.msix"
            if (Test-Path $msixOut) { Remove-Item $msixOut -Force }
            Write-Host "Packing $msixOut..." -ForegroundColor Cyan
            & $makeAppx pack /d $stageDir /p $msixOut /o
            if ($LASTEXITCODE -ne 0) { throw "makeappx pack ($a) failed" }

            $builtMsix += $msixOut
        } finally {
            Remove-Item -Recurse -Force $stageDir -ErrorAction SilentlyContinue
        }
    }

    $finalArtifact = $builtMsix[0]
    if ($builtMsix.Count -gt 1) {
        $bundleDir = Join-Path $env:TEMP ("vylt-msix-bundle-" + [guid]::NewGuid().ToString("N").Substring(0, 8))
        New-Item -ItemType Directory -Force -Path $bundleDir | Out-Null
        try {
            foreach ($p in $builtMsix) {
                Copy-Item $p $bundleDir
            }
            $bundleOut = Join-Path $OutDir "Vylt-$shortVer.msixbundle"
            if (Test-Path $bundleOut) { Remove-Item $bundleOut -Force }
            Write-Host "Bundling $bundleOut..." -ForegroundColor Cyan
            & $makeAppx bundle /d $bundleDir /p $bundleOut /bv $msixVer /o
            if ($LASTEXITCODE -ne 0) { throw "makeappx bundle failed" }
            $finalArtifact = $bundleOut
        } finally {
            Remove-Item -Recurse -Force $bundleDir -ErrorAction SilentlyContinue
        }
    }

    # Optional signing (for local sideload testing; Partner Center signs Store submissions automatically)
    if ($SelfSign -and -not $CertPath) {
        Write-Host "Creating/reusing self-signed local test certificate for $Publisher..." -ForegroundColor Yellow
        $cert = Get-ChildItem Cert:\CurrentUser\My |
            Where-Object { $_.Subject -eq $Publisher -and $_.HasPrivateKey } |
            Sort-Object NotAfter -Descending |
            Select-Object -First 1
        if (-not $cert) {
            $cert = New-SelfSignedCertificate -Type Custom -Subject $Publisher `
                -KeyUsage DigitalSignature -FriendlyName "Vylt Local MSIX Dev Cert" `
                -CertStoreLocation "Cert:\CurrentUser\My" `
                -TextExtension @("2.5.29.37={text}1.3.6.1.5.5.7.3.3", "2.5.29.19={text}")
        }
        $toSign = if ($builtMsix.Count -gt 1) { $builtMsix + @($finalArtifact) } else { @($finalArtifact) }
        foreach ($f in $toSign) {
            & $signTool sign /fd SHA256 /sha1 $cert.Thumbprint $f
            if ($LASTEXITCODE -ne 0) { throw "signtool failed for $f" }
        }
    } elseif ($CertPath) {
        $toSign = if ($builtMsix.Count -gt 1) { $builtMsix + @($finalArtifact) } else { @($finalArtifact) }
        foreach ($f in $toSign) {
            $signArgs = @("sign", "/fd", "SHA256", "/f", $CertPath)
            if ($CertPassword) { $signArgs += @("/p", $CertPassword) }
            $signArgs += $f
            & $signTool @signArgs
            if ($LASTEXITCODE -ne 0) { throw "signtool failed for $f" }
        }
    }

    $hash = (Get-FileHash -Algorithm SHA256 $finalArtifact).Hash.ToLower()
    $leaf = Split-Path -Leaf $finalArtifact
    "$hash  $leaf" | Set-Content -Encoding ASCII "$finalArtifact.sha256"

    $item = Get-Item $finalArtifact
    Write-Host ("Ready! {0} ({1:N2} MB)" -f $item.FullName, ($item.Length / 1MB)) -ForegroundColor Green
    Write-Host ("SHA256: {0}" -f $hash) -ForegroundColor DarkGray
} finally {
    Remove-Item Env:\GOARCH -ErrorAction SilentlyContinue
    Remove-Item Env:\GOOS -ErrorAction SilentlyContinue
    Pop-Location
}
