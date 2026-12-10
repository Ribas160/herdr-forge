# herdr runs this as the plugin's [[build]] step on Windows: it downloads the release binary named by the manifest
# version, verifies its SHA-256 and installs it as bin\herdr-forge.exe. Without a release it builds with Go.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
Set-StrictMode -Version 3.0

$repo = 'Ribas160/herdr-forge'
$root = Split-Path -Parent $PSScriptRoot
$target = Join-Path $root 'bin\herdr-forge.exe'

function Write-Note([string] $message) {
    [Console]::Error.WriteLine("herdr-forge: $message")
}

function Get-PluginVersion {
    foreach ($line in Get-Content -LiteralPath (Join-Path $root 'herdr-plugin.toml')) {
        if ($line -match '^\[') {
            break
        }

        if ($line -match '^version\s*=\s*"([^"]+)"') {
            return $Matches[1]
        }
    }

    return ''
}

function Get-AssetName {
    $arch = $env:PROCESSOR_ARCHITEW6432

    if (-not $arch) {
        $arch = $env:PROCESSOR_ARCHITECTURE
    }

    switch ($arch) {
        'AMD64' { return 'herdr-forge-windows-amd64.exe' }
        'ARM64' { return 'herdr-forge-windows-arm64.exe' }
        default { return '' }
    }
}

# Returns $true once installed, $false when no release binary is available; throws when one fails verification.
function Install-Release([string] $tmp) {
    $version = Get-PluginVersion
    $asset = Get-AssetName

    if (-not $version) {
        Write-Note 'no version in herdr-plugin.toml'
        return $false
    }

    if (-not $asset) {
        Write-Note "no release binary for $env:PROCESSOR_ARCHITECTURE"
        return $false
    }

    $base = "https://github.com/$repo/releases/download/v$version"
    $sums = Join-Path $tmp 'checksums.txt'
    $file = Join-Path $tmp $asset

    try {
        Invoke-WebRequest -UseBasicParsing -Uri "$base/checksums.txt" -OutFile $sums
        Invoke-WebRequest -UseBasicParsing -Uri "$base/$asset" -OutFile $file
    } catch {
        Write-Note "could not download $asset from release v$version ($($_.Exception.Message))"
        return $false
    }

    $want = ''

    foreach ($line in Get-Content -LiteralPath $sums) {
        $fields = $line -split '\s+'

        if ($fields.Count -ge 2 -and $fields[1].TrimStart('*') -eq $asset) {
            $want = $fields[0].ToLowerInvariant()
            break
        }
    }

    $got = (Get-FileHash -Algorithm SHA256 -LiteralPath $file).Hash.ToLowerInvariant()

    if (-not $want -or $want -ne $got) {
        throw "checksum missing or wrong for $asset from release v$version; refusing to install it"
    }

    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $target) | Out-Null
    Move-Item -Force -LiteralPath $file -Destination $target
    Write-Note "installed $asset from release v$version"

    return $true
}

[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
$tmp = Join-Path ([IO.Path]::GetTempPath()) ([IO.Path]::GetRandomFileName())
New-Item -ItemType Directory -Path $tmp | Out-Null
$failure = ''
$installed = $false

try {
    $installed = Install-Release $tmp
} catch {
    $failure = $_.Exception.Message
} finally {
    Remove-Item -Recurse -Force -LiteralPath $tmp -ErrorAction SilentlyContinue
}

if ($failure) {
    Write-Note $failure
    exit 1
}

if ($installed) {
    exit 0
}

if (Get-Command go -ErrorAction SilentlyContinue) {
    Write-Note 'building from source with Go'
    $ErrorActionPreference = 'Continue'
    Set-Location -LiteralPath $root
    & go build -o 'bin/herdr-forge.exe' ./cmd/herdr-forge
    exit $LASTEXITCODE
}

Write-Note 'cannot install: no release binary could be installed and Go is not on PATH.'
Write-Note 'Install Go 1.27+ from https://go.dev/dl, or check your network connection, then install the plugin again.'
exit 1
