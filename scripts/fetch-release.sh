#!/usr/bin/env bash
# Downloads a published katMusic release (the .deb and the Windows installer)
# into bin/release/<tag>/ and checks them against the release's SHA256SUMS.txt.
#   scripts/fetch-release.sh [tag|latest]     (default: latest)
# Prints the two package paths on the last two lines: deb, then exe.
set -euo pipefail

TAG="${1:-latest}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

# owner/repo from the git remote, e.g. https://github.com/owner/repo(.git)
slug="$(git -C "$ROOT" remote get-url origin 2>/dev/null | sed -nE 's#.*github\.com[:/]([^/]+/[^/.]+)(\.git)?$#\1#p')"
slug="${slug:-devinthemtn/katMusic}"

api="https://api.github.com/repos/$slug/releases/tags/$TAG"
[[ "$TAG" == "latest" ]] && api="https://api.github.com/repos/$slug/releases/latest"
auth=()
[[ -n "${GITHUB_TOKEN:-}" ]] && auth=(-H "Authorization: Bearer $GITHUB_TOKEN")

json="$(curl -fsSL "${auth[@]}" "$api")" || { echo "release $TAG not found in $slug" >&2; exit 1; }
tag="$(printf '%s' "$json" | python3 -c 'import json,sys; print(json.load(sys.stdin)["tag_name"])')"
out="$ROOT/bin/release/$tag"
mkdir -p "$out"

# name<TAB>url for the three assets we need
mapfile -t assets < <(printf '%s' "$json" | python3 -c '
import json, re, sys
for a in json.load(sys.stdin)["assets"]:
    n = a["name"]
    if n == "SHA256SUMS.txt" or re.fullmatch(r"katmusic_.*_amd64\.deb", n) or re.fullmatch(r"katMusic-.*-windows-x64-setup\.exe", n):
        print(n + "\t" + a["browser_download_url"])
')
[[ ${#assets[@]} -eq 3 ]] || { echo "release $tag is missing assets (found ${#assets[@]} of 3)" >&2; exit 1; }

echo "==> Downloading katMusic $tag from $slug" >&2
for a in "${assets[@]}"; do
  name="${a%%$'\t'*}"; url="${a#*$'\t'}"
  curl -fsSL "${auth[@]}" -o "$out/$name.part" "$url"
  mv "$out/$name.part" "$out/$name"
done
(cd "$out" && sha256sum -c --quiet SHA256SUMS.txt) || { echo "checksum mismatch in $out" >&2; exit 1; }
echo "    checksums OK" >&2

ls "$out"/katmusic_*_amd64.deb
ls "$out"/katMusic-*-windows-x64-setup.exe
