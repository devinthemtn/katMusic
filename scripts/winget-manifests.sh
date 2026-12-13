#!/usr/bin/env bash
# Writes the winget manifests for a published katMusic release, laid out the
# way microsoft/winget-pkgs keeps them:
#   bin/winget/manifests/d/devinthemtn/katMusic/<version>/*.yaml
#
#   scripts/winget-manifests.sh [tag]     (default: the latest release)
#
# The installer's SHA-256 comes from the release's SHA256SUMS.txt. This is for
# the first submission and for checking by hand (winget validate); after that,
# the CI release job opens each new version's update PR itself.
set -euo pipefail

ID="devinthemtn.katMusic"
SCHEMA="1.10.0"
TAG="${1:-latest}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
REPO="devinthemtn/katMusic"

api="https://api.github.com/repos/$REPO/releases/tags/$TAG"
[[ "$TAG" == "latest" ]] && api="https://api.github.com/repos/$REPO/releases/latest"
auth=()
[[ -n "${GITHUB_TOKEN:-}" ]] && auth=(-H "Authorization: Bearer $GITHUB_TOKEN")
json="$(curl -fsSL "${auth[@]}" "$api")" || { echo "release $TAG not found" >&2; exit 1; }

read -r tag date < <(printf '%s' "$json" | python3 -c '
import json, sys
r = json.load(sys.stdin)
print(r["tag_name"], r["published_at"][:10])')
version="${tag#v}"
exe="katMusic-$version-windows-x64-setup.exe"
url="https://github.com/$REPO/releases/download/$tag/$exe"

sums="$(curl -fsSL "https://github.com/$REPO/releases/download/$tag/SHA256SUMS.txt")"
sha="$(printf '%s\n' "$sums" | awk -v f="$exe" '$2 == f || $2 == "*"f {print toupper($1)}')"
[[ -n "$sha" ]] || { echo "$exe is not in $tag's SHA256SUMS.txt" >&2; exit 1; }

out="$ROOT/bin/winget/manifests/d/devinthemtn/katMusic/$version"
rm -rf "$out"
mkdir -p "$out"
header="# yaml-language-server: \$schema=https://aka.ms/winget-manifest"

cat > "$out/$ID.yaml" <<EOF
$header.version.$SCHEMA.schema.json

PackageIdentifier: $ID
PackageVersion: $version
DefaultLocale: en-US
ManifestType: version
ManifestVersion: $SCHEMA
EOF

# The installer is NSIS, per user (no admin prompt), silent with /S. Its
# uninstall entry is HKCU\...\Uninstall\katMusic, which is how winget tells
# that katMusic is installed and which version.
cat > "$out/$ID.installer.yaml" <<EOF
$header.installer.$SCHEMA.schema.json

PackageIdentifier: $ID
PackageVersion: $version
InstallerType: nullsoft
Scope: user
InstallModes:
- interactive
- silent
UpgradeBehavior: install
ProductCode: katMusic
ReleaseDate: $date
FileExtensions:
- aac
- aif
- aiff
- ape
- flac
- m3u
- m3u8
- m4a
- m4b
- mka
- mp3
- oga
- ogg
- opus
- wav
- wma
- wv
Installers:
- Architecture: x64
  InstallerUrl: $url
  InstallerSha256: $sha
ManifestType: installer
ManifestVersion: $SCHEMA
EOF

cat > "$out/$ID.locale.en-US.yaml" <<EOF
$header.defaultLocale.$SCHEMA.schema.json

PackageIdentifier: $ID
PackageVersion: $version
PackageLocale: en-US
Publisher: Thomas Koefod
PublisherUrl: https://github.com/devinthemtn
PublisherSupportUrl: https://github.com/$REPO/issues
PackageName: katMusic
PackageUrl: https://github.com/$REPO
License: MIT
LicenseUrl: https://github.com/$REPO/blob/main/LICENSE
ShortDescription: A fast, good-looking music and audiobook player with a floating mini bar.
Description: |-
  katMusic plays your music and audiobooks through libmpv. One click shrinks it to a small always-on-top bar.
  Audiobooks get their own mode, with chapters, a saved place in every book, per-book speed and a sleep timer.
  It can play on Chromecasts and Google Home / Nest speakers, and works with media keys and the Windows media overlay.
Moniker: katmusic
Tags:
- audio
- audiobooks
- chromecast
- flac
- mp3
- music
- music-player
- player
ReleaseNotesUrl: https://github.com/$REPO/releases/tag/$tag
ManifestType: defaultLocale
ManifestVersion: $SCHEMA
EOF

echo "$out"
