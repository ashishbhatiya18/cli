# cli

Command-line tools, each in its own directory with its own Go module (webtty: Rust), plus
[`common/`](common/), the code they share:

| CLI | What it does | Platforms |
|---|---|---|
| [`home`](home/) | Run a homelab from a Mac: nodes, stacks, deploys, upgrades, encrypted backups | macOS |
| [`down`](down/) | Download magnet links, torrents, YouTube and URLs, then clean up the leftovers | macOS, Linux |
| [`otelgenie`](otelgenie/) | From a collector endpoint to working OpenTelemetry, guided, on your own machine | macOS, Linux, Windows |
| [`taily`](taily/) | Use tailnet services (Jellyfin…) from devices on this network, as a Homebrew service | macOS, Linux |
| [`webtty`](webtty/) | Browser terminal (Claude, agy, shell), files and git diffs over SSH; Rust | Linux |

## Install

With Homebrew (`home` is macOS only, `webtty` Linux only):

```sh
brew install ashishbhatiya18/tap/home
brew install ashishbhatiya18/tap/down
brew install ashishbhatiya18/tap/otelgenie
brew install ashishbhatiya18/tap/webtty
brew install ashishbhatiya18/tap/taily
```

Or download the executable from the [releases](https://github.com/ashishbhatiya18/cli/releases):
each release (`<cli>-vX.Y.Z`) has, per platform, the plain executable
`<cli>_<os>_<arch>` (`.exe` on Windows), the same in an archive, and
`checksums.txt`. For example:

```sh
curl -fLo down https://github.com/ashishbhatiya18/cli/releases/download/down-v0.1.2/down_linux_amd64
chmod +x down && sudo mv down /usr/local/bin/
```

`down` also has an installer for Debian/Ubuntu that brings its dependencies:
`curl -fsSL https://raw.githubusercontent.com/ashishbhatiya18/cli/main/down/install.sh | sh`.

## Releasing

Push a tag named after the CLI:

```sh
git tag home-v0.15.2 && git push origin home-v0.15.2
```

`.github/workflows/<cli>.yml` tests the CLI, then `release.yml` builds it with
`scripts/build.sh <cli> <tag>`, publishes the GitHub release and writes the
formula(s) into [homebrew-tap](https://github.com/ashishbhatiya18/homebrew-tap)
with `<cli>/formula.sh` (secret `TAP_DEPLOY_KEY`: a write deploy key on the
tap). A release can be re-run for an existing tag from Actions → `<cli>` → Run
workflow. Dependabot updates are merged into a new patch release automatically
(`dependabot-release.yml`).

Build locally: `scripts/build.sh <cli>` (results in `dist/`).
