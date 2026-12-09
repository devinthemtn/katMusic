#!/usr/bin/env bash
# Downloads libmpv-2.dll (Windows x86_64) from shinchiro/mpv-winbuild-cmake
# into build/windows/libmpv/, verifying the archive's SHA-256 when GitHub
# publishes one. Usage: scripts/fetch-libmpv.sh [release-tag]   (default: pinned)
set -euo pipefail

TAG="${1:-${LIBMPV_TAG:-20261209}}"
REPO="shinchiro/mpv-winbuild-cmake"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/build/windows/libmpv"
DLL="$OUT/libmpv-2.dll"

if [[ -f "$DLL" && -f "$OUT/VERSION" && "$(cat "$OUT/VERSION")" == "$TAG" ]]; then
  echo "libmpv $TAG already present"
  exit 0
fi

command -v 7z >/dev/null || { echo "7z is required (apt install p7zip-full / choco install 7zip)" >&2; exit 1; }

api="https://api.github.com/repos/$REPO/releases/tags/$TAG"
[[ "$TAG" == "latest" ]] && api="https://api.github.com/repos/$REPO/releases/latest"
auth=()
[[ -n "${GITHUB_TOKEN:-}" ]] && auth=(-H "Authorization: Bearer $GITHUB_TOKEN")

# pick the plain x86_64 dev archive (not the -v3 CPU variant)
read -r name url digest < <(curl -fsSL "${auth[@]}" "$api" | python3 -c '
import json, re, sys
for a in json.load(sys.stdin)["assets"]:
    if re.fullmatch(r"mpv-dev-x86_64-\d{8}-git-[0-9a-f]+\.7z", a["name"]):
        print(a["name"], a["browser_download_url"], a.get("digest") or "-")
        break
')
[[ -n "${url:-}" ]] || { echo "no x86_64 dev archive in release $TAG" >&2; exit 1; }

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
echo "downloading $name"
curl -fsSL -o "$tmp/$name" "$url"

if [[ "$digest" == sha256:* ]]; then
  echo "${digest#sha256:}  $tmp/$name" | sha256sum -c --quiet
  echo "sha256 verified"
else
  echo "warning: release publishes no digest; not verified" >&2
fi

7z e -y -o"$tmp/x" "$tmp/$name" libmpv-2.dll >/dev/null
mkdir -p "$OUT"
mv "$tmp/x/libmpv-2.dll" "$DLL"
echo "$TAG" > "$OUT/VERSION"
echo "$name" > "$OUT/SOURCE"
echo "libmpv-2.dll ($TAG) -> $DLL"
