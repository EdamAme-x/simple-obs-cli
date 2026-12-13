# End-to-end test for install.ps1 and `obs-cli update` against a local mirror (Windows).
# Usage: pwsh scripts/test-install.ps1   (needs go, python)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$work = Join-Path ([IO.Path]::GetTempPath()) ("obs-cli-test-" + [guid]::NewGuid())
New-Item -ItemType Directory -Force "$work\www\versions" | Out-Null
$arch = (go env GOARCH).Trim()
$plat = "windows_$arch"
$listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, 0); $listener.Start()
$port = $listener.LocalEndpoint.Port; $listener.Stop()
$base = "http://127.0.0.1:$port"
$python = if (Get-Command python -ErrorAction SilentlyContinue) { 'python' } else { 'python3' }

function Invoke-Fail($msg) { throw "FAIL: $msg" }
function Invoke-Build($v) {
    $dir = "$work\www\dl\$v"; New-Item -ItemType Directory -Force $dir | Out-Null
    $env:CGO_ENABLED = '0'
    Push-Location $root
    try {
        go build -trimpath -ldflags "-s -w -X main.version=$v" -o "$dir\obs-cli_$plat.exe" ./cmd/obs-cli
        if ($LASTEXITCODE) { Invoke-Fail "build $v" }
        $h = (Get-FileHash -Algorithm SHA256 "$dir\obs-cli_$plat.exe").Hash.ToLowerInvariant()
        Set-Content -NoNewline -Path "$dir\checksums.txt" -Value "$h  obs-cli_$plat.exe`n"
        $m = go run ./tools/genmanifest -version $v -checksums "$dir\checksums.txt" -download "$base/dl/$v"
        if ($LASTEXITCODE) { Invoke-Fail "manifest $v" }
        Set-Content -Path "$work\www\versions\$v.json" -Value ($m -join "`n")
    }
    finally { Pop-Location }
}
function Invoke-Install($extra = @{}) {
    $saved = @{}
    $vars = @{ OBS_CLI_DIST_URL = $base; OBS_CLI_INSTALL_DIR = "$work\bin"; OBS_CLI_NO_MODIFY_PATH = '1'; OBS_CLI_VERSION = $null }
    foreach ($k in $extra.Keys) { $vars[$k] = $extra[$k] }
    foreach ($k in $vars.Keys) { $saved[$k] = [Environment]::GetEnvironmentVariable($k); [Environment]::SetEnvironmentVariable($k, $vars[$k]) }
    try { & "$root\install.ps1" | Out-Null }
    finally { foreach ($k in $saved.Keys) { [Environment]::SetEnvironmentVariable($k, $saved[$k]) } }
}

Invoke-Build 'v0.0.1'; Invoke-Build 'v9.9.9'
Copy-Item "$work\www\versions\v9.9.9.json" "$work\www\manifest.json"
$server = Start-Process -PassThru -WindowStyle Hidden -FilePath $python -ArgumentList '-m', 'http.server', $port, '--bind', '127.0.0.1', '--directory', "$work\www"
try {
    for ($i = 0; $i -lt 50; $i++) { try { Invoke-WebRequest -UseBasicParsing "$base/manifest.json" | Out-Null; break } catch { Start-Sleep -Milliseconds 200 } }
    $exe = "$work\bin\obs-cli.exe"

    Invoke-Install
    if ((& $exe version) -ne 'v9.9.9') { Invoke-Fail 'latest version' }
    Write-Host 'ok: install latest'

    Invoke-Install @{ OBS_CLI_VERSION = '0.0.1' }
    if ((& $exe version) -ne 'v0.0.1') { Invoke-Fail 'pinned version' }
    Write-Host 'ok: pinned version'

    $env:OBS_CLI_DIST_URL = $base
    & $exe update | Out-Null
    if ($LASTEXITCODE) { Invoke-Fail 'update' }
    if ((& $exe version) -ne 'v9.9.9') { Invoke-Fail 'updated version' }
    Write-Host 'ok: obs-cli update (replaces the running .exe)'

    Add-Content -Path "$work\www\dl\v9.9.9\obs-cli_$plat.exe" -Value 'tampered'
    Remove-Item -Recurse -Force "$work\bin"
    $failed = $false
    try { Invoke-Install } catch { $failed = $_.Exception.Message -like '*checksum mismatch*' }
    if (-not $failed) { Invoke-Fail 'tampered binary accepted' }
    if (Test-Path $exe) { Invoke-Fail 'binary left behind' }
    Write-Host 'ok: checksum verification'
    Write-Host 'all installer tests passed'
}
finally {
    Stop-Process -Id $server.Id -ErrorAction SilentlyContinue
    Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
}
