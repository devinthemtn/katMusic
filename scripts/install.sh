#!/usr/bin/env bash
# Installs katMusic packages. Called by `task install`.
#   scripts/install.sh linux [x.deb]        install the .deb (sudo apt)
#   scripts/install.sh windows [setup.exe]  from WSL: run the Windows installer
#                                           silently and put a `katmusic-win`
#                                           launcher in ~/.local/bin
#   scripts/install.sh all [x.deb] [setup.exe]
#                                           both (Windows only under WSL); a
#                                           failure in one doesn't stop the other
# Without paths, the local builds in bin/ are used.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$ROOT/bin"

install_linux() {
  local deb="${1:-$BIN/katmusic.deb}"
  [[ -f "$deb" ]] || { echo "missing $deb; run: task linux:package" >&2; exit 1; }
  echo "==> Installing the Linux package (sudo)"
  if command -v apt-get >/dev/null; then
    # apt resolves the dependencies (libmpv2, GTK 4, WebKitGTK 6); it needs ./
    sudo apt-get install -y --reinstall "$deb"
  else
    sudo dpkg -i "$deb"
  fi
  echo "    installed /usr/bin/katmusic"
}

# win_env VAR prints a Windows environment variable, e.g. LOCALAPPDATA.
win_env() {
  (cd /mnt/c && cmd.exe /d /c "echo %$1%" 2>/dev/null) | tr -d '\r'
}

install_windows_from_wsl() {
  local setup="${1:-$BIN/katMusic-amd64-installer.exe}"
  [[ -f "$setup" ]] || { echo "missing $setup; run: task windows:package" >&2; exit 1; }
  command -v cmd.exe >/dev/null || { echo "Windows interop (cmd.exe) not available" >&2; exit 1; }

  local appdata temp exe
  appdata="$(wslpath -u "$(win_env LOCALAPPDATA)")"
  temp="$(wslpath -u "$(win_env TEMP)")"
  exe="$appdata/Programs/katMusic/katMusic.exe"

  # The installer can't replace katMusic.exe while it runs: ask it to close.
  if tasklist.exe /FI "IMAGENAME eq katMusic.exe" /NH 2>/dev/null | grep -qi katmusic.exe; then
    echo "==> Closing the running Windows katMusic"
    taskkill.exe /IM katMusic.exe >/dev/null 2>&1 || true
    for _ in $(seq 1 20); do
      tasklist.exe /FI "IMAGENAME eq katMusic.exe" /NH 2>/dev/null | grep -qi katmusic.exe || break
      sleep 0.5
    done
    if tasklist.exe /FI "IMAGENAME eq katMusic.exe" /NH 2>/dev/null | grep -qi katmusic.exe; then
      echo "katMusic is still running on Windows; close it and run again" >&2
      exit 1
    fi
  fi

  echo "==> Installing the Windows app (per user, silent)"
  # run from a Windows folder: installers misbehave when started from \\wsl$
  local tmp="$temp/katMusic-setup-$$.exe"
  cp "$setup" "$tmp"
  (cd /mnt/c && "$tmp" /S) || { rm -f "$tmp"; echo "Windows installer failed" >&2; exit 1; }
  rm -f "$tmp"
  [[ -f "$exe" ]] || { echo "installer finished but $exe is missing" >&2; exit 1; }
  echo "    installed $(wslpath -w "$exe")"

  local wrapper="$HOME/.local/bin/katmusic-win"
  mkdir -p "$(dirname "$wrapper")"
  cat > "$wrapper" <<WRAP
#!/usr/bin/env bash
# katmusic-win: start the Windows katMusic from WSL (installed by katMusic's
# \`task install\`). File and folder arguments are passed as Windows paths, so
# \`katmusic-win song.mp3\` or \`katmusic-win ~/Music\` plays them; with
# katMusic already open they go to the running window.
exe='$exe'
if [[ ! -f "\$exe" ]]; then
  echo "katmusic-win: \$exe not found; run 'task install' in the katMusic repo" >&2
  exit 1
fi
args=()
for a in "\$@"; do
  if [[ "\$a" != -* && -e "\$a" ]]; then
    args+=("\$(wslpath -w "\$(realpath "\$a")")")
  else
    args+=("\$a")
  fi
done
# detached, from a Windows folder, so the shell isn't tied to the app
(cd /mnt/c && exec nohup "\$exe" "\${args[@]}" >/dev/null 2>&1 &)
WRAP
  chmod +x "$wrapper"
  echo "    launcher: $wrapper"
  case ":$PATH:" in
    *":$HOME/.local/bin:"*) ;;
    *) echo "    note: add ~/.local/bin to PATH to run katmusic-win" ;;
  esac
}

# install_all runs each half as its own bash process and reports both. (Not
# a subshell inside `if`: bash turns `set -e` off there, so a failed step
# would go unnoticed.)
install_all() {
  local linux=skipped windows=skipped failed=0
  if bash "$0" linux "${1:-}"; then linux=installed; else linux=FAILED; failed=1; fi
  if command -v cmd.exe >/dev/null; then
    if bash "$0" windows "${2:-}"; then windows=installed; else windows=FAILED; failed=1; fi
  else
    windows="skipped (not WSL)"
  fi
  echo
  echo "==> Summary"
  echo "    Linux:   $linux"
  echo "    Windows: $windows"
  return $failed
}

cmd="${1:-}"
shift || true
case "$cmd" in
  linux) install_linux "${1:-}" ;;
  windows) install_windows_from_wsl "${1:-}" ;;
  all) install_all "${1:-}" "${2:-}" ;;
  *) echo "usage: $0 linux [deb] | windows [setup.exe] | all [deb] [setup.exe]" >&2; exit 2 ;;
esac
