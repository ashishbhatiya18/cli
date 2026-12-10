#!/usr/bin/env bash
# Writes down.rb for one release into a tap's Formula dir; it downloads the
# archives of the GitHub release.
#
#   down/formula.sh VERSION FORMULA_DIR      (after scripts/build.sh down)
set -euo pipefail

version="${1:?VERSION}" out="${2:?FORMULA_DIR}"
root="$(cd "$(dirname "$0")/.." && pwd)"
base="https://github.com/ashishbhatiya18/cli/releases/download/down-v$version"
sum() { awk -v f="$1" '$2 == f {print $1}' "$root/dist/checksums.txt" | grep . || { echo "no checksum for $1" >&2; exit 1; }; }
pick() { # pick <os>: the arm/intel archives of one OS
  printf '    on_arm do\n      url "%s"\n      sha256 "%s"\n    end\n' "$base/down_$1_arm64.tar.gz" "$(sum "down_$1_arm64.tar.gz")"
  printf '    on_intel do\n      url "%s"\n      sha256 "%s"\n    end\n' "$base/down_$1_amd64.tar.gz" "$(sum "down_$1_amd64.tar.gz")"
}

cat > "$out/down.rb" <<RUBY
class Down < Formula
  desc "Download magnet links, torrents, YouTube and URLs, then clean up the leftovers"
  homepage "https://github.com/ashishbhatiya18/cli/tree/main/down"
  version "$version"
  license "MIT"

  on_macos do
$(pick darwin)
  end
  on_linux do
$(pick linux)
  end

  depends_on "aria2"    # torrents and direct downloads
  depends_on "deno"     # JS runtime yt-dlp needs for YouTube
  depends_on "ffmpeg"   # audio extraction, merging, embedding
  depends_on "sevenzip" # unpacking rar/7z, multi-part included
  depends_on "yt-dlp"

  def install
    bin.install "down"
  end

  test do
    assert_match "down", shell_output("#{bin}/down version")
  end
end
RUBY
