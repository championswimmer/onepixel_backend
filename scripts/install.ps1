param(
    [string]$Version = $(if ($env:ONEPIXEL_VERSION) { $env:ONEPIXEL_VERSION } else { "latest" }),
    [string]$InstallDir = $(if ($env:ONEPIXEL_INSTALL_DIR) { $env:ONEPIXEL_INSTALL_DIR } else { "" }),
    [string]$CreateAlias = $(if ($env:ONEPIXEL_CREATE_ALIAS) { $env:ONEPIXEL_CREATE_ALIAS } else { "" }),
    [string]$Repo = $(if ($env:ONEPIXEL_REPO) { $env:ONEPIXEL_REPO } else { "championswimmer/onepixel_backend" }),
    [string]$DownloadBaseUrl = $(if ($env:ONEPIXEL_DOWNLOAD_BASE_URL) { $env:ONEPIXEL_DOWNLOAD_BASE_URL } else { "" })
)

$ErrorActionPreference = "Stop"

try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
} catch {
    # Ignore on platforms where SecurityProtocol/Tls12 is managed by the runtime.
}

function Get-OnepixelArch {
    $rawArch = $null
    try {
        $rawArch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
    } catch {
        $rawArch = $null
    }

    if ([string]::IsNullOrWhiteSpace($rawArch)) {
        if ($env:PROCESSOR_ARCHITEW6432) {
            $rawArch = $env:PROCESSOR_ARCHITEW6432
        } else {
            $rawArch = $env:PROCESSOR_ARCHITECTURE
        }
    }

    switch -Regex ($rawArch) {
        '^(?i)(X64|AMD64)$' { return "amd64" }
        '^(?i)ARM64$'       { return "arm64" }
        '^(?i)X86$'         { return "386" }
        default             { throw "Unsupported Windows architecture: '$rawArch'." }
    }
}

function Test-IsInteractive {
    foreach ($arg in [Environment]::GetCommandLineArgs()) {
        if ($arg -match '^(?i)-NonI') {
            return $false
        }
    }
    if (-not [Environment]::UserInteractive) {
        return $false
    }
    try {
        if ([Console]::IsInputRedirected) {
            return $false
        }
    } catch {
        return $false
    }
    try {
        $null = $Host.UI.RawUI
        return $true
    } catch {
        return $false
    }
}

if ([string]::IsNullOrWhiteSpace($InstallDir)) {
    $localAppData = $env:LOCALAPPDATA
    if ([string]::IsNullOrWhiteSpace($localAppData)) {
        $localAppData = [Environment]::GetFolderPath([Environment+SpecialFolder]::LocalApplicationData)
    }
    if ([string]::IsNullOrWhiteSpace($localAppData)) {
        throw "Could not determine LOCALAPPDATA path. Set ONEPIXEL_INSTALL_DIR explicitly."
    }
    $InstallDir = Join-Path $localAppData "Programs\onepixel"
}
if ($InstallDir -notmatch '^[A-Za-z]:[\\/]$') {
    $InstallDir = $InstallDir.TrimEnd('\', '/')
}

$arch = Get-OnepixelArch
$asset = "onepixel-cli-windows-$arch.zip"
$checksumsFile = "onepixel-cli-checksums.txt"

if (-not [string]::IsNullOrWhiteSpace($DownloadBaseUrl)) {
    $baseUrl = $DownloadBaseUrl.TrimEnd('/')
} elseif ([string]::IsNullOrWhiteSpace($Version) -or $Version -eq "latest") {
    $baseUrl = "https://github.com/$Repo/releases/latest/download"
} else {
    $baseUrl = "https://github.com/$Repo/releases/download/$Version"
}

$tempDir = Join-Path ([System.IO.Path]::GetTempPath()) ("onepixel-install-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $tempDir -Force | Out-Null

try {
    $assetPath = Join-Path $tempDir $asset
    $checksumsPath = Join-Path $tempDir $checksumsFile
    $extractDir = Join-Path $tempDir "extracted"

    Write-Host "Downloading $asset from $baseUrl..."
    Invoke-WebRequest -Uri "$baseUrl/$asset" -OutFile $assetPath -UseBasicParsing
    Invoke-WebRequest -Uri "$baseUrl/$checksumsFile" -OutFile $checksumsPath -UseBasicParsing

    $expectedHash = $null
    foreach ($line in (Get-Content -Path $checksumsPath)) {
        $trimmed = $line.Trim()
        if ([string]::IsNullOrWhiteSpace($trimmed)) {
            continue
        }
        $parts = $trimmed -split '\s+'
        if ($parts.Length -ge 2) {
            $fileName = $parts[1].TrimStart('*')
            if ($fileName -eq $asset) {
                $expectedHash = $parts[0].ToLowerInvariant()
                break
            }
        }
    }

    if ([string]::IsNullOrWhiteSpace($expectedHash)) {
        throw "Checksum entry for '$asset' not found in $checksumsFile."
    }

    $actualHash = (Get-FileHash -Path $assetPath -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($actualHash -ne $expectedHash) {
        throw "SHA256 checksum verification failed for $asset. Expected: $expectedHash, Actual: $actualHash"
    }
    Write-Host "Checksum verified ($actualHash)."

    Expand-Archive -Path $assetPath -DestinationPath $extractDir -Force
    $extractedExe = Join-Path $extractDir "onepixel.exe"
    if (-not (Test-Path -Path $extractedExe)) {
        throw "Extracted archive did not contain 'onepixel.exe'."
    }

    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    $onepixelExe = Join-Path $InstallDir "onepixel.exe"
    Copy-Item -Path $extractedExe -Destination $onepixelExe -Force
    Write-Host "Installed onepixel to $onepixelExe"

    if ([string]::IsNullOrWhiteSpace($CreateAlias)) {
        if (Test-IsInteractive) {
            $reply = $null
            $promptFailed = $false
            try {
                $reply = Read-Host "Create '1px' shortcut for 'onepixel'? [Y/n]"
            } catch {
                $promptFailed = $true
            }
            if ($promptFailed) {
                $CreateAlias = "yes"
                Write-Host "Console prompt unavailable; creating '1px' shortcut (set `$env:ONEPIXEL_CREATE_ALIAS='no' to skip)."
            } elseif ([string]::IsNullOrWhiteSpace($reply) -or $reply -match '^(?i)y(es)?$') {
                $CreateAlias = "yes"
            } elseif ($reply -match '^(?i)n(o)?$') {
                $CreateAlias = "no"
            } else {
                Write-Host "Unrecognized response '$reply', skipping '1px' shortcut."
                $CreateAlias = "no"
            }
        } else {
            $CreateAlias = "yes"
            Write-Host "No interactive console detected; creating '1px' shortcut (set `$env:ONEPIXEL_CREATE_ALIAS='no' to skip)."
        }
    }

    $aliasEnabled = $false
    if ($CreateAlias -match '^(?i)(yes|y|true|1)$') {
        $aliasEnabled = $true
    } elseif ($CreateAlias -notmatch '^(?i)(no|n|false|0)$') {
        throw "Invalid ONEPIXEL_CREATE_ALIAS value '$CreateAlias' (expected 'yes' or 'no')."
    }

    if ($aliasEnabled) {
        $aliasExe = Join-Path $InstallDir "1px.exe"
        if (Test-Path -Path $aliasExe) {
            Remove-Item -Path $aliasExe -Force
        }
        try {
            New-Item -ItemType HardLink -Path $aliasExe -Target $onepixelExe | Out-Null
            Write-Host "Created shortcut hardlink $aliasExe -> $onepixelExe"
        } catch {
            Copy-Item -Path $onepixelExe -Destination $aliasExe -Force
            Write-Host "Created shortcut copy $aliasExe"
        }
    }

    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    $pathEntries = @()
    if (-not [string]::IsNullOrWhiteSpace($userPath)) {
        $pathEntries = $userPath -split ';' | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
    }
    $alreadyInUserPath = $false
    foreach ($entry in $pathEntries) {
        if ($entry.TrimEnd('\', '/') -ieq $InstallDir) {
            $alreadyInUserPath = $true
            break
        }
    }
    if (-not $alreadyInUserPath) {
        $newUserPath = ($pathEntries + $InstallDir) -join ';'
        [Environment]::SetEnvironmentVariable("Path", $newUserPath, "User")
        Write-Host "Added '$InstallDir' to User PATH (restart your terminal for new sessions to pick it up)."
    }

    $sessionEntries = @()
    if (-not [string]::IsNullOrWhiteSpace($env:Path)) {
        $sessionEntries = $env:Path -split ';' | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
    }
    $alreadyInSessionPath = $false
    foreach ($entry in $sessionEntries) {
        if ($entry.TrimEnd('\', '/') -ieq $InstallDir) {
            $alreadyInSessionPath = $true
            break
        }
    }
    if (-not $alreadyInSessionPath) {
        $env:Path = ($sessionEntries + $InstallDir) -join ';'
    }

    Write-Host ""
    Write-Host "Installed version:"
    & $onepixelExe version

    Write-Host ""
    Write-Host "Next steps:"
    Write-Host "  onepixel login"
    if ($aliasEnabled) {
        Write-Host "  1px login"
    }
} finally {
    if (Test-Path -Path $tempDir) {
        Remove-Item -Path $tempDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}
