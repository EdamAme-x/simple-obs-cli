# Third-party notices

## obs-websocket protocol description

`internal/spec/protocol.json` is the machine-readable protocol description from
[obsproject/obs-websocket](https://github.com/obsproject/obs-websocket)
(`docs/generated/protocol.json`), copyright the obs-websocket authors, distributed
under the GNU General Public License v2.0. It is embedded in the binary to generate
help text. To update it, replace the file with a newer upstream copy.

## Go modules

Go dependencies and their licenses are listed in `go.mod`; run
`go run github.com/google/go-licenses@latest report ./...` for a full report.
They are: github.com/coder/websocket (ISC), github.com/BurntSushi/toml (MIT),
github.com/minio/selfupdate (Apache-2.0), aead.dev/minisign (MIT),
golang.org/x/crypto, golang.org/x/mod, golang.org/x/sys (BSD-3-Clause).
