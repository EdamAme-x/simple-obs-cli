# Contributing

## Development

Requires Go (the version in `go.mod`; it is downloaded automatically).

```sh
make test      # race-enabled tests with coverage
make lint      # golangci-lint, shellcheck
make e2e       # installer / self-update end-to-end tests (needs python3)
make snapshot  # local release build with goreleaser
```

No OBS install is needed: tests use the fake server in `internal/obstest`.

## Pull requests

- PR titles must follow [Conventional Commits](https://www.conventionalcommits.org/)
  (`feat:`, `fix:`, `docs:`, ...). They become the squash commit and drive versioning.
- Add tests for behavior changes. CI enforces a coverage minimum.
- All CI checks (`ci-ok`) must pass.

## Releases

Every push to `master` with a `feat:`, `fix:` or breaking commit since the last tag is
released automatically: svu picks the next version from the Conventional Commits, the
workflow tags it, builds binaries with goreleaser, attests them, and publishes the update
manifest to the `dist` branch, which installers and `obs-cli update` read from
raw.githubusercontent.com.

## Architecture

```
cmd/obs-cli          composition root: wires infra into the CLI
internal/cli         presentation: flags, commands (cmd_*.go), help, output
internal/usecase     application logic and the ports (interfaces) it needs
internal/domain      pure logic: protocol, connection, release, updatecheck (state machine)
internal/infra       adapters: obsws (WebSocket), obslocal, configfile, filecache,
                     httpget, protocolsrc, releasesrc, binreplace
internal/obstest     fake obs-websocket server and protocol fixture for tests
```

Dependencies point inward: `cli -> usecase -> domain`; `infra` implements `usecase` ports.

## Validation

Do not hand-write field checks. Declare rules as `validate:"..."` struct tags
([go-playground/validator](https://github.com/go-playground/validator)) and call
`valid.Struct`. Project-specific rules (`semver`, `platform`, `wsurl`, `duration`)
live in `internal/domain/valid`; add a rule there, with a message in `hints` and a
table entry in `valid_test.go`. Data read from disk or the network (config, cache,
manifests, protocol.json) is validated where it is decoded.

## obs-websocket protocol

obs-cli does not hardcode the protocol. Request names are passed to OBS as-is, and
`protocol.json` for the connected version is downloaded from upstream and cached.
The `upstream` workflow checks daily that the latest upstream description still parses.
