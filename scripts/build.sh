#!/usr/bin/env bash
# Builds one CLI for every platform it ships on and packs it for a release.
#
#   scripts/build.sh home|down|otelgenie|webtty|taily [VERSION]
#
# Writes to dist/: per platform the plain executable (<cli>_<os>_<arch>[.exe]),
# an archive holding only it (.tar.gz, or .zip on Windows), and checksums.txt
# over all of them. The Homebrew formulas and install scripts read these names.
set -euo pipefail

cli="${1:?say which CLI: home, down, otelgenie, webtty or taily}"
version="${2:-dev}"
version="${version#"$cli"-}"
version="${version#v}"
root="$(cd "$(dirname "$0")/.." && pwd)"

case "$cli" in
  home)      targets="darwin/arm64 darwin/amd64" ;; # macOS only: osascript, Keychain, launchd
  down|taily) targets="darwin/arm64 darwin/amd64 linux/amd64 linux/arm64" ;;
  otelgenie) targets="darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64 windows/arm64" ;;
  # Rust, cross-built as static musl with cargo-zigbuild. No macOS builds:
  # ring's C code doesn't cross-compile to macOS from Linux, and macOS runners
  # are rarely available.
  webtty)    targets="linux/amd64 linux/arm64" ;;
  *) echo "unknown CLI: $cli" >&2; exit 1 ;;
esac

cd "$root/$cli"
if [ "$cli" = otelgenie ]; then # the page, built as plain files, goes inside the program
  (cd web && npm ci --silent && npm run build)
  rm -rf cmd/otelgenie/ui && cp -R web/out cmd/otelgenie/ui
fi
if [ "$cli" = webtty ]; then # the server embeds web/dist
  (cd web && npm ci --silent && npm run build)
fi

dist="$root/dist"
rm -rf "$dist" && mkdir -p "$dist"
for target in $targets; do
  os="${target%/*}" arch="${target#*/}"
  exe="$cli"; [ "$os" = windows ] && exe="$cli.exe"
  stage="$dist/stage/$os-$arch"
  mkdir -p "$stage"
  if [ "$cli" = webtty ]; then
    triple="$( [ "$arch" = arm64 ] && echo aarch64 || echo x86_64 )-$( [ "$os" = darwin ] && echo apple-darwin || echo unknown-linux-musl )"
    (cd server && cargo zigbuild --quiet --release --locked --target "$triple")
    cp "server/target/$triple/release/webtty" "$stage/$exe"
  else
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
      go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$stage/$exe" "./cmd/$cli"
  fi
  name="${cli}_${os}_$arch"
  if [ "$os" = windows ]; then
    (cd "$stage" && zip -q "$dist/$name.zip" "$exe")
    cp "$stage/$exe" "$dist/$name.exe"
  else
    tar -C "$stage" -czf "$dist/$name.tar.gz" "$exe"
    cp "$stage/$exe" "$dist/$name"
  fi
done
rm -rf "$dist/stage"
# The page copied in replaced the tracked stand-in; put it back.
[ "$cli" = otelgenie ] && git -C "$root" checkout -q -- otelgenie/cmd/otelgenie/ui/index.html 2>/dev/null || true
cd "$dist"
if command -v sha256sum >/dev/null; then sha256sum -- *; else shasum -a 256 -- *; fi > checksums.txt
ls -1 "$dist"
