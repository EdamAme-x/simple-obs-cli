# Install obs-cli: irm https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/main/install.ps1 | iex
# Env: OBS_CLI_VERSION (default: latest), OBS_CLI_INSTALL_DIR (default: %LOCALAPPDATA%\Programs\obs-cli)
$ErrorActionPreference = 'Stop'
$repo = 'EdamAme-x/simple-obs-cli'
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$base = if ($env:OBS_CLI_VERSION) { "https://github.com/$repo/releases/download/$env:OBS_CLI_VERSION" } else { "https://github.com/$repo/releases/latest/download" }
$dir = if ($env:OBS_CLI_INSTALL_DIR) { $env:OBS_CLI_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\obs-cli' }
New-Item -ItemType Directory -Force -Path $dir | Out-Null
$exe = Join-Path $dir 'obs-cli.exe'
Invoke-WebRequest -UseBasicParsing "$base/obs-cli_windows_$arch.exe" -OutFile $exe
Write-Host "installed: $exe"

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (-not $userPath) { $userPath = '' }
if (($userPath -split ';') -notcontains $dir) {
  [Environment]::SetEnvironmentVariable('Path', (($userPath.TrimEnd(';') + ";$dir").TrimStart(';')), 'User')
  Write-Host "added $dir to your PATH"
}
if (($env:Path -split ';') -notcontains $dir) { $env:Path += ";$dir" }
