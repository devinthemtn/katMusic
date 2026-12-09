#!/usr/bin/env bash
# Regenerates the chapter test files with ffmpeg: 6 s of tone with three
# chapters ("Opening" 0–2 s, "Middle" 2–4.5 s, "Ending" 4.5–6 s) as an .m4b
# (MP4 chapter track) and an .mp3 (ID3v2 CHAP frames).
set -euo pipefail
cd "$(dirname "$0")"
meta=$(mktemp)
trap 'rm -f "$meta"' EXIT
cat > "$meta" <<'META'
;FFMETADATA1
title=Chapter Test
artist=Test Author
[CHAPTER]
TIMEBASE=1/1000
START=0
END=2000
title=Opening
[CHAPTER]
TIMEBASE=1/1000
START=2000
END=4500
title=Middle
[CHAPTER]
TIMEBASE=1/1000
START=4500
END=6000
title=Ending
META
src=(-f lavfi -i sine=frequency=330:duration=6:sample_rate=22050 -i "$meta" -map 0:a -map_metadata 1 -map_chapters 1 -ac 1)
ffmpeg -v error -y "${src[@]}" -c:a aac -b:a 16k -f mp4 chapters.m4b
ffmpeg -v error -y "${src[@]}" -c:a libmp3lame -b:a 16k -id3v2_version 3 chapters.mp3
