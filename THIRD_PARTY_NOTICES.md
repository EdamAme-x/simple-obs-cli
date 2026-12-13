# Third-party notices

## obs-websocket protocol description

obs-cli does not include obs-websocket's `protocol.json`. At runtime it downloads the
description matching the connected server from
[obsproject/obs-websocket](https://github.com/obsproject/obs-websocket)
(`docs/generated/protocol.json`, GPL-2.0) and caches it locally to generate help and
type arguments. `internal/obstest/testdata/protocol.json` is a small hand-written test
fixture in the same format.

## Go modules

Go dependencies and their licenses are listed in `go.mod`; run
`go run github.com/google/go-licenses@latest report ./...` for a full report.
They are: github.com/coder/websocket (ISC), github.com/BurntSushi/toml (MIT),
github.com/minio/selfupdate (Apache-2.0), aead.dev/minisign (MIT),
github.com/go-playground/validator/v10, github.com/go-playground/locales,
github.com/go-playground/universal-translator, github.com/gabriel-vasile/mimetype,
github.com/leodido/go-urn, github.com/kballard/go-shellquote (MIT), golang.org/x/crypto, golang.org/x/mod,
golang.org/x/net, golang.org/x/sys, golang.org/x/text (BSD-3-Clause).
