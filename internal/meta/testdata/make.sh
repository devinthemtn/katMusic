#!/usr/bin/env bash
# Regenerates the 1.3 s test clips with ffmpeg. Expected durations (from
# ffprobe) are in duration_test.go.
set -euo pipefail
cd "$(dirname "$0")"
src=(-f lavfi -i sine=frequency=440:duration=1.3:sample_rate=44100 -ac 1)
ff() { ffmpeg -v error -y "${src[@]}" "$@"; }
ff -c:a libmp3lame -b:a 32k cbr.mp3
ff -c:a libmp3lame -q:a 9 vbr.mp3
ff -c:a libmp3lame -b:a 32k -write_xing 0 noxing.mp3
ff -c:a flac clip.flac
ff -c:a libvorbis -q:a 0 clip.ogg
ff -c:a libopus -b:a 16k clip.opus
ff -c:a aac -b:a 24k clip.m4a
ff -ar 8000 -c:a pcm_u8 clip.wav
ff -c:a wmav2 -b:a 24k clip.wma
