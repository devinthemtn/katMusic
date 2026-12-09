#!/usr/bin/env bash
# Renders build/appicon.svg to build/appicon.png (1024) and the About box's
# frontend/src/assets/appicon-96.png. `task icon` then makes icon.ico.
#
# Uses a headless Chromium browser, so the SVG is drawn exactly as a browser
# would: Edge on WSL (always installed on Windows), else chromium/google-chrome.
# Resizing needs python3 with Pillow.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
svg=$root/build/appicon.svg
png=$root/build/appicon.png
small=$root/frontend/src/assets/appicon-96.png

shoot() { # browser, svg path/url, out path, profile dir, as the browser sees them
  "$1" --headless=new --disable-gpu --hide-scrollbars --no-first-run \
    --default-background-color=00000000 --user-data-dir="$4" \
    --window-size=1024,1024 --screenshot="$3" "$2" >/dev/null 2>&1
}

edge="/mnt/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe"
if grep -qi microsoft /proc/sys/kernel/osrelease 2>/dev/null && [ -x "$edge" ]; then
  # Edge is a Windows program: give it Windows paths under %TEMP%
  wtemp=$(cmd.exe /d /c 'echo %TEMP%' 2>/dev/null | tr -d '\r')
  tmp="$(wslpath -u "$wtemp")/katmusic-icon"
  rm -rf "$tmp" && mkdir -p "$tmp" && cp "$svg" "$tmp/appicon.svg"
  w="$wtemp\\katmusic-icon"
  shoot "$edge" "$w\\appicon.svg" "$w\\out.png" "$w\\profile"
else
  browser=$(command -v chromium || command -v chromium-browser || command -v google-chrome || true)
  [ -n "$browser" ] || { echo "no Chromium/Chrome/Edge found to render the SVG" >&2; exit 1; }
  tmp=$(mktemp -d)
  shoot "$browser" "file://$svg" "$tmp/out.png" "$tmp/profile"
fi
[ -s "$tmp/out.png" ] || { echo "rendering failed" >&2; exit 1; }
cp "$tmp/out.png" "$png"
rm -rf "$tmp"

python3 - "$png" "$small" <<'PY'
import sys
from PIL import Image
im = Image.open(sys.argv[1])
assert im.size == (1024, 1024) and im.mode == "RGBA", (im.size, im.mode)
assert im.getpixel((2, 2))[3] == 0, "corner not transparent"
im.resize((96, 96), Image.LANCZOS).save(sys.argv[2], optimize=True)
PY
echo "wrote $png"
echo "wrote $small"
