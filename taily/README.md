# taily

Use services on your tailnet from devices that can't run Tailscale, such as a
TV on another network. Run taily on a laptop on that network: it joins the
tailnet itself (embedded Tailscale, no Tailscale app needed) and serves each
configured service on a local port, as a Homebrew service.

```
TV ──http──▶ laptop:8096 (taily) ══tailnet══▶ https://jelly.ab18.in (Jellyfin)
```

## Install

```sh
brew install ashishbhatiya18/tap/taily   # macOS or Linux
taily install
```

`taily install` writes `$(brew --prefix)/etc/taily/config.yaml` if it's missing,
logs in to Tailscale, and starts the service (`brew services start taily`).
It then prints the address to use, e.g. `jelly: http://192.168.1.20:8096`: in
the TV's Jellyfin app, add that as the server.

### Logging in to Tailscale

The first `taily install` prints a login URL: open it on any device and approve
the machine. Or use an auth key, handy over SSH:

1. Tailscale admin console → **Settings → Keys → Generate auth key**
   (<https://login.tailscale.com/admin/settings/keys>). Leave *Reusable* and
   *Ephemeral* off; the key is used once.
2. `TS_AUTHKEY=tskey-auth-… taily install`
3. Admin console → **Machines** → the `taily` machine → **Disable key expiry**,
   so it stays on the tailnet past 180 days.

The login is kept in `$(brew --prefix)/var/taily`.

## Config

```yaml
hostname: taily # this machine's name on the tailnet
services:
  - name: jelly
    upstream: https://jelly.ab18.in # any http(s) URL reachable on the tailnet
    port: 8096                      # local port it is served on
```

Add a service with another port, then run `taily install` again to restart.

## Commands

```
taily install     write the config if missing, log in, start the brew service
taily uninstall   stop the brew service (keeps config and login)
taily serve       run in the foreground (what the service runs)
```

Logs: `$(brew --prefix)/var/log/taily.log`.

On Linux, brew services are systemd user units: to keep taily running while
you're logged out, `sudo loginctl enable-linger $USER`. On macOS the service
runs while you're logged in; allow incoming connections if the firewall asks.
