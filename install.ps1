# Install obs-cli on Windows:
#   irm https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/master/install.ps1 | iex
#
# Environment:
#   OBS_CLI_VERSION         version to install, e.g. v1.2.3 (default: latest)
#   OBS_CLI_INSTALL_DIR     install directory (default: %LOCALAPPDATA%\Programs\obs-cli)
#   OBS_CLI_NO_MODIFY_PATH  set to 1 to leave the user PATH untouched
#   OBS_CLI_DIST_URL        manifest base URL, e.g. an internal mirror
#                           (default: https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/dist)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
# Windows PowerShell 5.1 defaults to older TLS versions.
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

function Install-ObsCli {
    $distUrl = if ($env:OBS_CLI_DIST_URL) { $env:OBS_CLI_DIST_URL.TrimEnd('/') } else { 'https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/dist' }
    $dir = if ($env:OBS_CLI_INSTALL_DIR) { $env:OBS_CLI_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\obs-cli' }
    $arch = switch ($env:PROCESSOR_ARCHITECTURE) {
        'AMD64' { 'amd64' }
        'ARM64' { 'arm64' }
        default { throw "unsupported architecture: $env:PROCESSOR_ARCHITECTURE" }
    }
    $platform = "windows_$arch"

    $version = if ($env:OBS_CLI_VERSION) { $env:OBS_CLI_VERSION } else { 'latest' }
    $manifestUrl = if ($version -eq 'latest') { "$distUrl/manifest.json" }
    elseif ($version.StartsWith('v')) { "$distUrl/versions/$version.json" }
    else { "$distUrl/versions/v$version.json" }

    $manifest = Invoke-RestMethod -UseBasicParsing -Uri $manifestUrl
    $asset = $manifest.assets.$platform
    if (-not $asset) { throw "no build for $platform in $manifestUrl" }

    Write-Host "downloading obs-cli $($manifest.version) ($platform)"
    New-Item -ItemType Directory -Force -Path $dir | Out-Null
    $tmp = Join-Path $dir 'obs-cli.exe.download'
    try {
        Invoke-WebRequest -UseBasicParsing -Uri $asset.url -OutFile $tmp
        $got = (Get-FileHash -Algorithm SHA256 -Path $tmp).Hash.ToLowerInvariant()
        if ($got -ne $asset.sha256.ToLowerInvariant()) {
            throw "checksum mismatch for $($asset.url) (expected $($asset.sha256), got $got)"
        }
        $exe = Join-Path $dir 'obs-cli.exe'
        Move-Item -Force -Path $tmp -Destination $exe
    }
    finally {
        if (Test-Path $tmp) { Remove-Item -Force $tmp }
    }
    Write-Host "installed $exe $(& $exe version)"

    if ($env:OBS_CLI_NO_MODIFY_PATH -eq '1') { return }
    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (-not $userPath) { $userPath = '' }
    if (($userPath -split ';') -notcontains $dir) {
        $newPath = (($userPath.TrimEnd(';') + ";$dir").TrimStart(';'))
        [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
        Write-Host "added $dir to your PATH"
    }
    if (($env:Path -split ';') -notcontains $dir) { $env:Path = "$env:Path;$dir" }
}

Install-ObsCli
