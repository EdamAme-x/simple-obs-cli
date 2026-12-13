# Security policy

## Supported versions

Only the latest release receives fixes. Update with `obs-cli update`.

## Reporting a vulnerability

Please report privately through
[GitHub Security Advisories](https://github.com/EdamAme-x/simple-obs-cli/security/advisories/new).
Do not open a public issue. You will get an acknowledgement within 3 business days.

## Verifying downloads

Every release binary has a SHA-256 in `checksums.txt` and a signed build-provenance
attestation. The installers and `obs-cli update` check the SHA-256 automatically.
To verify provenance yourself:

```sh
gh attestation verify obs-cli_linux_amd64 --repo EdamAme-x/simple-obs-cli
```

## Security notes

- obs-cli reads the obs-websocket password from OBS's own settings only when
  connecting to a loopback address.
- obs-websocket does not support TLS. Use it on trusted networks, or put a TLS
  proxy in front of OBS for remote access.
- Updates are only downloaded over HTTPS (plain HTTP is allowed only for loopback mirrors).
