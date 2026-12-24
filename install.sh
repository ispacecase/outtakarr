#!/bin/sh
# Installs Outtakarr for the user who runs this, and starts it. No administrator rights, no Docker, nothing to
# compile. It writes one file, ~/.local/bin/outtakarr, and settings go in ~/.local/share/outtakarr.
#
#   curl -fsSL https://github.com/ispacecase/outtakarr/releases/latest/download/install.sh | sh
#
# Words after "sh -s --" go to the program instead of a plain start:
#   ... | sh -s -- start --base /outtakarr
#   ... | sh -s -- helper --allow /home/me/media --stay
#   ... | sh -s -- demo
set -eu

main() {
  from="${OUTTAKARR_FROM:-${RECLAIMARR_FROM:-https://github.com/ispacecase/outtakarr/releases/latest/download}}"
  dir="${OUTTAKARR_BIN:-${RECLAIMARR_BIN:-$HOME/.local/bin}}"
  app="$dir/outtakarr"

  [ "$(uname -s)" = Linux ] || no "Outtakarr runs on Linux. Install it on the server that holds your media, and open it from here in a browser."
  case "$(uname -m)" in
    x86_64 | amd64) kind=amd64 ;;
    aarch64 | arm64) kind=arm64 ;;
    armv6* | armv7* | armv8*) kind=arm ;;
    *) no "There is no version for this kind of processor ($(uname -m))." ;;
  esac
  for x in gzip sha256sum; do command -v $x >/dev/null || no "This needs the program $x, which is not here."; done
  if command -v curl >/dev/null; then get() { curl -fsSL --retry 2 -o "$2" "$1"; }
  elif command -v wget >/dev/null; then get() { wget -q -O "$2" "$1"; }
  else no "This needs curl or wget, and neither is here."; fi

  before="$dir/reclaimarr" # what this app was called until version 1.0.3
  if [ -x "$app" ] && "$app" version >/dev/null 2>&1; then
    OUTTAKARR_FROM="$from" "$app" update
  elif [ -x "$before" ] && "$before" version >/dev/null 2>&1; then
    echo "Reclaimarr is now called Outtakarr. Bringing yours along, with everything in it."
    RECLAIMARR_FROM="$from" "$before" update
    [ -x "$app" ] || "$before" status >/dev/null || true # it moves in the first time it runs
    [ -x "$app" ] || app="$before"
  else
    tmp="$(mktemp -d)"
    trap 'rm -rf "$tmp"' EXIT
    trap 'exit 1' HUP INT TERM
    file="outtakarr-linux-$kind.gz"
    echo "Downloading Outtakarr"
    get "$from/$file" "$tmp/$file" && get "$from/SHA256SUMS" "$tmp/all" || no "The download did not work. Nothing was installed."
    grep "  $file\$" "$tmp/all" >"$tmp/sum" && (cd "$tmp" && sha256sum -c sum >/dev/null 2>&1) ||
      no "The download does not match its checksum, so it was thrown away. Nothing was installed."
    mkdir -p "$dir"
    gzip -dc "$tmp/$file" >"$app.new"
    chmod 755 "$app.new"
    "$app.new" version >/dev/null 2>&1 || { rm -f "$app.new"; no "The program cannot run from $dir. Some servers forbid programs there. Pick another folder with OUTTAKARR_BIN=/folder in front of sh."; }
    mv -f "$app.new" "$app"
    echo "Installed $("$app" version) in $dir"
    rm -rf "$tmp"
  fi

  case ":$PATH:" in
    *":$dir:"*) ;;
    *) echo "To type just “outtakarr” later, log out and in again, or use $app" ;;
  esac
  [ $# -gt 0 ] || set -- start
  exec "$app" "$@"
}

no() { echo "$1" >&2; exit 1; }

main "$@"
