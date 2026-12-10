#!/usr/bin/env bash
# Writes home's Homebrew formulas for one release into a tap's Formula dir:
# home.rb and one companion formula per background job (Homebrew allows one
# service per formula). They download the archives of the GitHub release.
#
#   home/formula.sh VERSION FORMULA_DIR      (after scripts/build.sh home)
set -euo pipefail

version="${1:?VERSION}" out="${2:?FORMULA_DIR}"
root="$(cd "$(dirname "$0")/.." && pwd)"
base="https://github.com/ashishbhatiya18/cli/releases/download/home-v$version"
sum() { awk -v f="$1" '$2 == f {print $1}' "$root/dist/checksums.txt" | grep . || { echo "no checksum for $1" >&2; exit 1; }; }
urls="  on_arm do
    url \"$base/home_darwin_arm64.tar.gz\"
    sha256 \"$(sum home_darwin_arm64.tar.gz)\"
  end
  on_intel do
    url \"$base/home_darwin_amd64.tar.gz\"
    sha256 \"$(sum home_darwin_amd64.tar.gz)\"
  end"
homepage="https://github.com/ashishbhatiya18/cli/tree/main/home"

cat > "$out/home.rb" <<RUBY
class Home < Formula
  desc "Run your homelab from your Mac: nodes, stacks, upgrades and encrypted backups"
  homepage "$homepage"
  version "$version"
  license "MIT"

$urls

  depends_on :macos
  depends_on "libpq" # pg_restore/psql/pg_dump for backup validation and restores

  def install
    bin.install "home"
  end

  def caveats
    <<~EOS
      Run \`home\` to set up your nodes and \`home br setup\` for backups, then
      \`home install\` to start the background jobs, one brew service each:
      home-backup, home-check, home-cleanup, home-deploy, home-videos (see \`home jobs\`).
      Coming from hbr? \`home br\` picks up your hbr settings automatically.
    EOS
  end

  test do
    assert_match "home", shell_output("#{bin}/home version")
  end
end
RUBY

# Each job's formula installs a launcher that runs `home jobs run <job> --if-due`.
job() { # job <name> <interval seconds> <description> [extra dependency]
  local cls dep=""
  [ -n "${4:-}" ] && dep="  depends_on \"$4\""
  cls="Home$(tr '[:lower:]' '[:upper:]' <<< "${1:0:1}")${1:1}"
  cat > "$out/home-$1.rb" <<RUBY
class ${cls} < Formula
  desc "home background job: $3"
  homepage "$homepage"
  version "$version"
  license "MIT"

$urls

  depends_on "ashishbhatiya18/tap/home"
$dep

  def install
    (libexec/"home-$1").write <<~SH
      #!/bin/sh
      exec "#{HOMEBREW_PREFIX}/bin/home" jobs run $1 --if-due
    SH
    (libexec/"home-$1").chmod 0755
  end

  # Started by \`home install\` (or \`brew services start home-$1\`).
  service do
    run [opt_libexec/"home-$1"]
    run_type :interval
    interval $2
    environment_variables PATH: "#{HOMEBREW_PREFIX}/bin:#{HOMEBREW_PREFIX}/opt/libpq/bin:/usr/bin:/bin:/usr/sbin:/sbin"
    log_path var/"log/home-$1.log"
    error_log_path var/"log/home-$1.log"
  end

  test do
    assert_predicate libexec/"home-$1", :executable?
  end
end
RUBY
}
job backup 900 "encrypted backups (home br) when due"
job check 900 "daily node and update check with a notification"
job cleanup 3600 "daily pruning of unused images and caches on every node"
job deploy 300 "deploys new node bundles with health checks and rollback"
job videos 300 "re-encoding of Immich videos while charging, to save disk space" ffmpeg
