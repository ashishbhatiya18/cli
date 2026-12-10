# CLAUDE.md

Monorepo of independent CLIs: Go `home/`, `down/`, `otelgenie/`, and Rust `webtty/` (`server/` embeds the Vite page in `web/dist`). Each has its own module and `README.md`, the Go ones a `CLAUDE.md` (otelgenie's is `otelgenie/web/CLAUDE.md`); read the one for the CLI you work on and run its tools inside that directory. The homelab repo builds its webtty container image from webtty's release executable (`nodes/ab/webtty/Dockerfile`, pinned version).

Shared code lives in the `common/` module (`github.com/ashishbhatiya18/cli/common`), which each CLI requires as `v0.0.0` with `replace … => ../common` in its go.mod (so builds need the whole repo checked out; Homebrew installs prebuilt binaries): `prompt` (terminal input from /dev/tty: lines, passwords, yes/no, choices; `PassphraseEnv` is opt-in, home sets it), `size` (`Bytes`, binary units), `brew` (Homebrew and `brew services`). Put code here only when two CLIs use it.

Shared release plumbing, used by every CLI:
- `scripts/build.sh <cli> [version]`: builds for the CLI's platforms (a `case` at the top; webtty with cargo, its Linux targets as static musl with cargo-zigbuild, so it runs on macOS) into `dist/`: plain executables `<cli>_<os>_<arch>[.exe]`, `.tar.gz` (Windows `.zip`) archives and `checksums.txt`. Formulas and `down/install.sh` depend on these names.
- `<cli>/formula.sh <version> <formula-dir>`: writes the CLI's Homebrew formula(s) from `dist/checksums.txt`, downloading from the GitHub release `<cli>-v<version>`.
- `.github/workflows/<cli>.yml`: tests on changes; on a `<cli>-vX.Y.Z` tag (or Run workflow with a tag) calls `release.yml`: build, GitHub release (`--latest=false`, several CLIs share the repo), push formulas to `ashishbhatiya18/homebrew-tap` with the `TAP_DEPLOY_KEY` secret.
- `dependabot-release.yml`: a merged Dependabot PR touching a CLI tags its next patch version and starts its release.

The homelab the `home` CLI manages is a separate repo (`ashishbhatiya18/homelab`).
