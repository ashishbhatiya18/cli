#!/usr/bin/env bash
# Writes webtty.rb for one release into a tap's Formula dir; it downloads the
# archives of the GitHub release.
#
#   webtty/formula.sh VERSION FORMULA_DIR    (after scripts/build.sh webtty)
set -euo pipefail

version="${1:?VERSION}" out="${2:?FORMULA_DIR}"
root="$(cd "$(dirname "$0")/.." && pwd)"
base="https://github.com/ashishbhatiya18/cli/releases/download/webtty-v$version"
sum() { awk -v f="$1" '$2 == f {print $1}' "$root/dist/checksums.txt" | grep . || { echo "no checksum for $1" >&2; exit 1; }; }
pick() { # pick <os>: the arm/intel archives of one OS
  printf '    on_arm do\n      url "%s"\n      sha256 "%s"\n    end\n' "$base/webtty_$1_arm64.tar.gz" "$(sum "webtty_$1_arm64.tar.gz")"
  printf '    on_intel do\n      url "%s"\n      sha256 "%s"\n    end\n' "$base/webtty_$1_amd64.tar.gz" "$(sum "webtty_$1_amd64.tar.gz")"
}

cat > "$out/webtty.rb" <<RUBY
class Webtty < Formula
  desc "Browser terminal (Claude, agy and shell tabs), files and git diffs over SSH"
  homepage "https://github.com/ashishbhatiya18/cli/tree/main/webtty"
  version "$version"
  license "MIT"

  on_macos do
$(pick darwin)
  end
  on_linux do
$(pick linux)
  end

  def install
    bin.install "webtty"
  end

  def caveats
    <<~EOS
      webtty is configured with environment variables (SSH_HOST, SSH_USER,
      SSH_KEY_FILE, SSH_HOST_FINGERPRINT, PORT…); see the README:
        https://github.com/ashishbhatiya18/cli/tree/main/webtty
    EOS
  end

  test do
    assert_predicate bin/"webtty", :executable?
  end
end
RUBY
