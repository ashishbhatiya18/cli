# webtty (`term.ab18.in`)

A `FROM scratch` Rust WebTTY workspace (`axum` + `russh` + `russh-sftp` + embedded `@xterm/xterm` / `diff2html` UI) that connects over SSH to a restricted `webtty` user on node `ab`.

## Features
- **Multi-tab PTY sessions**: `Claude`, `agy`, and `Shell` tabs with 256 KB ANSI scrollback replay across disconnects and optional `tmux` persistence.
- **File Explorer**: SFTP-backed directory tree and syntax-highlighted preview scoped strictly to `WORKSPACE_ROOT` (canonicalized, symlink-escape blocked, read-only by default).
- **Git Diff Viewer**: Repo status, unstaged/staged/HEAD diffs, and recent commit diffs rendered with `diff2html`.
- **Artifacts / share links**: the same share model as the old claudecode stack. Each Claude session gets a share space, `~webtty/share/s/<session-id>/`, and is told about it by a SessionStart hook. Whatever Claude publishes there appears in the left panel's **Artifacts** tab, and at `https://term.ab18.in/share/s/<session-id>#<file>` next to the session's chat history. That link works for anyone who can sign in through Authelia. Published HTML/SVG is only served from `/share/raw` with `CSP: sandbox`, giving it an opaque origin.
- **OAuth Callback Relay**: Paste any `http://localhost:<port>/callback?...` URL from your local browser into the **OAuth Relay** modal to deliver it to `127.0.0.1:<port>` on `ab`.

### Share space setup (automatic)

On every start the server installs, over SFTP as the SSH user:
- `~/.claude/hooks/webtty-share-hook.sh` (from `server/src/share-hook.sh`; needs `jq` on the host)
- a SessionStart hook entry for it, plus the share directory in `permissions.additionalDirectories`, merged into `~/.claude/settings.json` (other settings are kept; an invalid file is left alone)
- the share directory itself

Settings (all optional): `SHARE_BASE_URL` (default `https://term.ab18.in/share`), `SHARE_DIR` (default `~/share`), `CLAUDE_PROJECTS_DIR` (default `~/.claude/projects`). Sessions started before the hook was installed have no share space until they're resumed or restarted.

## Install

```sh
brew install ashishbhatiya18/tap/webtty
```

Linux only (amd64, arm64; no macOS builds). Or download the static executable
(`webtty_linux_<arch>`) from the
[`webtty-v*` releases](https://github.com/ashishbhatiya18/cli/releases). The homelab's
`term.ab18.in` container image is that Linux executable in a `FROM scratch` image, built by
the homelab repo (`nodes/ab/webtty`), which also has the host setup.

## Configuration

Environment variables: `PORT` (7681), `SSH_HOST`, `SSH_PORT` (22), `SSH_USER`, `SSH_KEY_FILE`,
`SSH_HOST_FINGERPRINT` (`SHA256:…`; `SSH_ALLOW_INSECURE_HOST_KEY=true` only to test),
`WORKSPACE_ROOT`, `MAX_CONCURRENT_SESSIONS`, `MAX_WS_PAYLOAD_BYTES`, `ALLOW_FILE_WRITE`,
`ALLOW_OAUTH_RELAY`, `ALLOWED_ORIGINS`, and the share settings above.

```sh
SSH_HOST=10.10.10.11 SSH_USER=webtty SSH_KEY_FILE=~/.ssh/webtty \
  SSH_HOST_FINGERPRINT=SHA256:… webtty      # then open http://127.0.0.1:7681
```

## Develop

```sh
(cd web && npm ci && npm run build)   # the server embeds web/dist
(cd server && cargo test && cargo run --release)
../scripts/build.sh webtty            # Linux amd64/arm64 into ../dist/ (needs cargo-zigbuild and zig)
```

Release: push a `webtty-vX.Y.Z` tag (see the repository README).
