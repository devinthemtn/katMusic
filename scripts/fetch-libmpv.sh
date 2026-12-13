#!/usr/bin/env bash
# Downloads libmpv-2.dll (Windows x86_64) from shinchiro/mpv-winbuild-cmake
# into build/windows/libmpv/. Usage: scripts/fetch-libmpv.sh [release-tag]
#
# The pinned release is checked against the archive SHA-256 pinned below, so
# a re-uploaded asset can't slip into the installer. Any other tag must
# match GitHub's digest for the asset (or LIBMPV_SHA256 when it's set); the
# script prints the hash, to pin it here when updating.
set -euo pipefail

PINNED_TAG="20261209"
PINNED_SHA256="d35ca20b1e431ccee2fc2d3ba0da37d7f8734656af4377eec1315ac3f199e69b"

TAG="${1:-${LIBMPV_TAG:-$PINNED_TAG}}"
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

want="${LIBMPV_SHA256:-}"
if [[ -z "$want" && "$TAG" == "$PINNED_TAG" ]]; then
  want="$PINNED_SHA256"
elif [[ -z "$want" && "$digest" == sha256:* ]]; then
  want="${digest#sha256:}"
fi
got="$(sha256sum "$tmp/$name" | cut -d' ' -f1)"
if [[ -z "$want" ]]; then
  echo "no SHA-256 to check $name against: set LIBMPV_SHA256=$got after checking it" >&2
  exit 1
fi
if [[ "$got" != "$want" ]]; then
  echo "SHA-256 mismatch for $name: got $got, want $want" >&2
  exit 1
fi
echo "sha256 verified ($got)"

7z e -y -o"$tmp/x" "$tmp/$name" libmpv-2.dll >/dev/null
mkdir -p "$OUT"
mv "$tmp/x/libmpv-2.dll" "$DLL"
echo "$TAG" > "$OUT/VERSION"
echo "$name" > "$OUT/SOURCE"
echo "libmpv-2.dll ($TAG) -> $DLL"
