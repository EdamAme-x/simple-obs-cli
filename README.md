# obs-cli

Control OBS Studio from the shell or from an AI agent (MCP). It's a single Go binary that covers every obs-websocket v5 request.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/main/install.sh | sh        # Linux / macOS
```
```powershell
irm https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/main/install.ps1 | iex             # Windows
```
Or `go install github.com/EdamAme-x/simple-obs-cli/cmd/obs-cli@latest`.

In OBS, open **Tools > WebSocket Server Settings > Enable WebSocket server**. That's all the setup there is:
obs-cli reads the port and password from OBS's own settings on the same machine.

## Use

```sh
obs-cli status
obs-cli scene "Scene 2"
obs-cli set-input-mute Mic true
obs-cli set-input-volume inputName=Mic inputVolumeDb=-10
obs-cli toggle-record
obs-cli shot out.png
obs-cli events CurrentProgramSceneChanged
obs-cli help                 # every request, generated from the official protocol
obs-cli help ai              # compact reference for LLMs
```

## Config

Precedence: flags (`--url --password --timeout`) > env (`OBS_URL OBS_PASSWORD`) > TOML > OBS's own settings.

```sh
obs-cli config init                  # creates the default config file
obs-cli --config remote.toml status
```
```toml
url = "ws://192.168.0.10:4455"
password = "..."
```

## MCP

```sh
claude mcp add obs -- obs-cli mcp
```
Tools: `obs_request` (any request), `obs_docs` (protocol reference), `obs_screenshot`.
