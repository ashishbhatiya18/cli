#!/usr/bin/env bash
# Writes taily.rb for one release into a tap's Formula dir; it downloads the
# archives of the GitHub release. The formula declares the brew service that
# `taily install` starts.
#
#   taily/formula.sh VERSION FORMULA_DIR      (after scripts/build.sh taily)
set -euo pipefail

version="${1:?VERSION}" out="${2:?FORMULA_DIR}"
root="$(cd "$(dirname "$0")/.." && pwd)"
base="https://github.com/ashishbhatiya18/cli/releases/download/taily-v$version"
sum() { awk -v f="$1" '$2 == f {print $1}' "$root/dist/checksums.txt" | grep . || { echo "no checksum for $1" >&2; exit 1; }; }
pick() { # pick <os>: the arm/intel archives of one OS
  printf '    on_arm do\n      url "%s"\n      sha256 "%s"\n    end\n' "$base/taily_$1_arm64.tar.gz" "$(sum "taily_$1_arm64.tar.gz")"
  printf '    on_intel do\n      url "%s"\n      sha256 "%s"\n    end\n' "$base/taily_$1_amd64.tar.gz" "$(sum "taily_$1_amd64.tar.gz")"
}

cat > "$out/taily.rb" <<RUBY
class Taily < Formula
  desc "Use services on your tailnet (Jellyfin…) from devices on this network"
  homepage "https://github.com/ashishbhatiya18/cli/tree/main/taily"
  version "$version"
  license "MIT"

  on_macos do
$(pick darwin)
  end
  on_linux do
$(pick linux)
  end

  def install
    bin.install "taily"
  end

  # Same paths taily install uses: \$(brew --prefix)/etc and /var.
  service do
    run [opt_bin/"taily", "serve", "--config", etc/"taily/config.yaml", "--state", var/"taily"]
    keep_alive true
    log_path var/"log/taily.log"
    error_log_path var/"log/taily.log"
  end

  def caveats
    <<~EOS
      Write the config, log in to Tailscale and start the service with:
        taily install
    EOS
  end

  test do
    assert_match "taily", shell_output("#{bin}/taily version")
  end
end
RUBY
