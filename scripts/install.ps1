param(
    [string]$Version = $env:SOPHIA_VERSION,
    [string]$InstallDir = "$env:LOCALAPPDATA\Programs\sophiacode",
    [string]$Repo = "DI3G0Amador/sophiacode-go"
)

function Install-SophiaCode {
    param(
        [string]$Version,
        [string]$InstallDir,
        [string]$Repo
    )

    $ErrorActionPreference = "Stop"
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

    $rawArch = $env:PROCESSOR_ARCHITECTURE
    if ([string]::IsNullOrWhiteSpace($rawArch)) {
        $rawArch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
    }

    switch ($rawArch.ToLowerInvariant()) {
        "amd64"  { $arch = "amd64" }
        "x64"    { $arch = "amd64" }
        "x86_64" { $arch = "amd64" }
        "arm64"  { $arch = "arm64" }
        default {
            throw "Unsupported architecture: $rawArch. Download a release archive from https://github.com/$Repo/releases"
        }
    }

    if ([string]::IsNullOrWhiteSpace($Version)) {
        $apiUrl = "https://api.github.com/repos/$Repo/releases/latest"
        $release = Invoke-RestMethod -Uri $apiUrl -Headers @{ "User-Agent" = "sophiacode-installer" }
        $Version = $release.tag_name
        if ([string]::IsNullOrWhiteSpace($Version)) {
            throw "Could not resolve latest release tag from $apiUrl"
        }
    }

    if ($Version.StartsWith("v")) {
        $tag = $Version
        $ver = $Version.Substring(1)
    } else {
        $ver = $Version
        $tag = "v$Version"
    }

    $archive = "sophiacode_${ver}_windows_${arch}.zip"
    $baseUrl = "https://github.com/$Repo/releases/download/$tag"

    $tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("sophiacode-install-" + [System.Guid]::NewGuid().ToString("N"))
    New-Item -ItemType Directory -Path $tmpDir | Out-Null

    try {
        $zipPath = Join-Path $tmpDir $archive
        $checksumsPath = Join-Path $tmpDir "checksums.txt"

        Write-Host "Downloading SophiaCode $tag (windows/$arch)..."
        Invoke-WebRequest -Uri "$baseUrl/$archive" -OutFile $zipPath -UseBasicParsing
        Invoke-WebRequest -Uri "$baseUrl/checksums.txt" -OutFile $checksumsPath -UseBasicParsing

        $expectedLine = Get-Content -Path $checksumsPath | Where-Object { $_ -match "\s+$([regex]::Escape($archive))$" } | Select-Object -First 1
        if (-not $expectedLine) {
            throw "Checksum entry for '$archive' not found in checksums.txt."
        }
        $expected = ($expectedLine.Trim() -split "\s+")[0].ToLowerInvariant()
        $actual = (Get-FileHash -Path $zipPath -Algorithm SHA256).Hash.ToLowerInvariant()

        if ($actual -ne $expected) {
            throw "SHA-256 verification failed for $archive (expected $expected, got $actual)."
        }

        Expand-Archive -Path $zipPath -DestinationPath $tmpDir -Force
        New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
        Copy-Item -Path (Join-Path $tmpDir "sophiacode.exe") -Destination (Join-Path $InstallDir "sophiacode.exe") -Force

        $normalizedTarget = $InstallDir.TrimEnd("\")
        $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
        $userParts = @()
        if (-not [string]::IsNullOrWhiteSpace($userPath)) {
            $userParts = $userPath -split ";" | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
        }
        $inUserPath = $false
        foreach ($p in $userParts) {
            if ($p.TrimEnd("\").Equals($normalizedTarget, [System.StringComparison]::OrdinalIgnoreCase)) {
                $inUserPath = $true
                break
            }
        }
        if (-not $inUserPath) {
            $newUserPath = if ([string]::IsNullOrWhiteSpace($userPath)) { $InstallDir } else { "$userPath;$InstallDir" }
            [Environment]::SetEnvironmentVariable("Path", $newUserPath, "User")
            Write-Host "Added $InstallDir to your User PATH."
        }

        $sessionParts = @()
        if (-not [string]::IsNullOrWhiteSpace($env:Path)) {
            $sessionParts = $env:Path -split ";" | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
        }
        $inSessionPath = $false
        foreach ($p in $sessionParts) {
            if ($p.TrimEnd("\").Equals($normalizedTarget, [System.StringComparison]::OrdinalIgnoreCase)) {
                $inSessionPath = $true
                break
            }
        }
        if (-not $inSessionPath) {
            $env:Path = if ([string]::IsNullOrWhiteSpace($env:Path)) { $InstallDir } else { "$env:Path;$InstallDir" }
        }

        Write-Host "Installed SophiaCode $tag to $(Join-Path $InstallDir 'sophiacode.exe')"
        Write-Host "Run 'sophiacode version' to verify."
    } finally {
        if (Test-Path $tmpDir) {
            Remove-Item -Path $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
        }
    }
}

Install-SophiaCode -Version $Version -InstallDir $InstallDir -Repo $Repo
