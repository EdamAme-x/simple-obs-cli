# obs-cli

[![ci](https://github.com/EdamAme-x/simple-obs-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/EdamAme-x/simple-obs-cli/actions/workflows/ci.yml)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/EdamAme-x/simple-obs-cli/badge)](https://scorecard.dev/viewer/?uri=github.com/EdamAme-x/simple-obs-cli)

Simple CLI for OBS Studio. It is a single binary that can send any obs-websocket v5 request.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/master/install.sh | sh   # Linux / macOS
```
```powershell
irm https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/master/install.ps1 | iex        # Windows
```

Then in OBS, enable **Tools > WebSocket Server Settings > Enable WebSocket server**. obs-cli reads
the port and password from OBS's own settings, so nothing else needs configuring.

## Use

```sh
obs-cli                  # help: commands, flags, and every request of your OBS
obs-cli status
obs-cli scene "Scene 2"
obs-cli set-input-mute Mic true
obs-cli set-input-volume inputName=Mic inputVolumeDb=-10
obs-cli create-scene --scene-name Intro   # --key value works too
obs-cli toggle-record
obs-cli shot out.png
obs-cli events CurrentProgramSceneChanged
obs-cli events InputVolumeMeters                          # high-volume events too
obs-cli batch start-record "sleep sleepMillis=3000" stop-record   # one RequestBatch
obs-cli call MyNewRequest '{"any":"data"}'                # exact name, data as is
obs-cli raw '{"op":6,"d":{"requestType":"GetVersion"}}'   # any obs-websocket message
obs-cli help get-scene-list
obs-cli help ai          # compact reference for AI agents
```

obs-cli works as a proxy. It sends any request name to OBS, so new OBS requests work without
updating obs-cli. On connect it downloads the protocol description matching your OBS version and
caches it, then uses it to generate help and to type arguments.

For scripts and agents, use `--json`. Results go to stdout as JSON. Errors and notices go to stderr as
JSON lines. Exit codes are `0` ok, `1` error, `2` usage, `3` cannot connect, `4` OBS rejected the request.

## Shortcuts

Put the commands you repeat in a script and bind it to a hotkey, a Stream Deck button or a launcher:

```sh
# intro.sh (intro.bat works the same; cmd.exe and PowerShell 7 understand && too)
obs-cli scene Intro && obs-cli set-input-mute Mic false && obs-cli start-record
```

Steps OBS should run back to back, in one round trip, go in a file for `batch` (one request per line):

```sh
obs-cli batch --execution-type serial-frame @intro.txt
```

## Configuration

Each setting comes from the first source that sets it: flags, then environment, then the config file,
then OBS's own settings.

```sh
obs-cli config           # show the resolved settings
obs-cli config init      # create the config file
obs-cli config temp      # create a throwaway config in the temp dir (scripts, AI agents)
obs-cli --config remote.toml status
```
```toml
url = "ws://192.168.0.10:4455"
password = "..."
timeout = "5s"
json = false
update_notice = true
```

`obs-cli help` lists every flag and environment variable.

## Updates

When a newer release exists, every command prints a notice on stderr. Run `obs-cli update` to install
it; the SHA-256 is verified. To hide the notice, use `--no-update-notice`,
`OBS_CLI_NO_UPDATE_NOTICE=1` or `update_notice = false`.

Installer variables: `OBS_CLI_VERSION` (e.g. `v1.2.3`), `OBS_CLI_INSTALL_DIR`, `OBS_CLI_NO_MODIFY_PATH=1`,
and `OBS_CLI_DIST_URL`.

Releases are described by `manifest.json` on the [`dist`](https://github.com/EdamAme-x/simple-obs-cli/tree/dist)
branch. To mirror releases internally, host that file, `versions/*.json` and the binaries, then set
`OBS_CLI_DIST_URL`. See [SECURITY.md](SECURITY.md) for provenance verification.

## License

MIT. See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
