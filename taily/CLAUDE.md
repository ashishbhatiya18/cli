# CLAUDE.md

## What this is

`taily` is a Go CLI that serves services on a tailnet (first: Jellyfin at `https://jelly.ab18.in`) on local ports, for devices that can't run Tailscale (a TV). It embeds Tailscale with `tailscale.com/tsnet` (no tailscaled) and runs as a Homebrew service on macOS and Linux. Everything is in `cmd/taily/main.go`.

## Commands

```sh
make build && make vet && make test
./taily serve --config /tmp/c.yaml --state /tmp/ts   # foreground, no brew needed
```

## How it works

- Config (`$(brew --prefix)/etc/taily/config.yaml`): `hostname` (tailnet machine name) and `services` (`name`, `upstream` http(s) URL, local `port`), validated by `loadConfig`. `install` writes `exampleConfig` when missing.
- `serve`: one `tsnet.Server` (state in `$(brew --prefix)/var/taily`) and one `httputil.ReverseProxy` per service on `:port`. The transport resolves the upstream name with the tailnet's DNS (`LocalClient().QueryDNS`: MagicDNS and split DNS; ab18.in names are not in public DNS), then the system resolver, and dials the IP through tsnet. `SetURL` sends the upstream's Host, so its TLS certificate and vhost match. One listener failing stops all, so the service restarts whole.
- `install`: logs in in the foreground (login URL, or `TS_AUTHKEY`, which tsnet reads itself), then `brew services start|restart taily` via `common/brew`. The service's command line is the `service do` block in `formula.sh`; keep its paths in step with `main`'s defaults.
- Releasing: push a `taily-vX.Y.Z` tag (`.github/workflows/taily.yml` → `release.yml`; darwin and linux, amd64/arm64).
