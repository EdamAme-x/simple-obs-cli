# obs-cli

[![ci](https://github.com/EdamAme-x/simple-obs-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/EdamAme-x/simple-obs-cli/actions/workflows/ci.yml)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/EdamAme-x/simple-obs-cli/badge)](https://scorecard.dev/viewer/?uri=github.com/EdamAme-x/simple-obs-cli)

Control OBS Studio from the command line. It's a single binary that covers every obs-websocket v5 request.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/main/install.sh | sh   # Linux / macOS
```
```powershell
irm https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/main/install.ps1 | iex        # Windows
```

Then in OBS, turn on **Tools > WebSocket Server Settings > Enable WebSocket server**. obs-cli reads
the port and password from OBS's own settings, so no other configuration is needed.

## Use

```sh
obs-cli status
obs-cli scene "Scene 2"
obs-cli set-input-mute Mic true
obs-cli set-input-volume inputName=Mic inputVolumeDb=-10
obs-cli toggle-record
obs-cli shot out.png
obs-cli events CurrentProgramSceneChanged
obs-cli help            # every request, generated from the official protocol
obs-cli help ai         # compact reference for AI agents
obs-cli update          # update to the latest release
```

Exit codes: `0` success, `1` error, `2` usage error.

## Configuration

Settings are taken from the first of these that sets them: flags (`--url`, `--password`, `--timeout`), then
environment variables (`OBS_URL`, `OBS_PASSWORD`, `OBS_TIMEOUT`), then the config file, then OBS's own settings.

```sh
obs-cli config init                    # create the config file (obs-cli config path shows where)
obs-cli --config remote.toml status
```
```toml
url = "ws://192.168.0.10:4455"
password = "..."
timeout = "5s"
```

## Installer options

| Variable | Purpose |
|---|---|
| `OBS_CLI_VERSION` | Install a specific version, e.g. `v1.2.3` |
| `OBS_CLI_INSTALL_DIR` | Install directory |
| `OBS_CLI_NO_MODIFY_PATH=1` | Leave shell profiles and the user PATH untouched |
| `OBS_CLI_DIST_URL` | Manifest location, e.g. an internal mirror (also used by `obs-cli update`) |

Releases are described by `manifest.json` on the [`dist`](https://github.com/EdamAme-x/simple-obs-cli/tree/dist)
branch, which records each platform's download URL and SHA-256. The installers and `obs-cli update` verify that hash.
To mirror releases internally, host `manifest.json`, `versions/*.json` and the binaries, then set `OBS_CLI_DIST_URL`.
See [SECURITY.md](SECURITY.md) for provenance verification.

## License

MIT. Embeds the obs-websocket protocol description (GPL-2.0); see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
