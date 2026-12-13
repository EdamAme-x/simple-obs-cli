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

Merging to `main` updates a release PR (release-please). Merging that PR tags the
release, builds binaries with goreleaser, attests them, and publishes the update
manifest to the `dist` branch, which installers and `obs-cli update` read from
raw.githubusercontent.com.

## Updating the obs-websocket protocol

Replace `internal/spec/protocol.json` with the upstream
`docs/generated/protocol.json` and run `make test`.
