# katMusic

A desktop music player for Windows and Linux. It plays MP3, FLAC, OGG/Vorbis, Opus, M4A/AAC, WAV, WMA and more. It can shrink to a **340×32 floating mini bar** that stays above other windows and fits on another window's title bar. It has a full **audiobook mode** (below), and it can **cast to Google Cast devices**: Chromecasts, Google Home / Nest speakers and speaker groups.

Built with Go + [Wails v3](https://v3.wails.io) (Svelte + TypeScript UI) and [libmpv](https://mpv.io) for playback.

## Audiobooks

Audiobooks get their own mode, not just a playlist of long tracks:

* **Kept apart from music.** Books come from their own folders and never mix into the music library. A book always plays in order, and music's shuffle and repeat settings come back when music plays again.
* **A book is a book, however it's stored.** It can be a single `.m4b`, or a folder of files. Multi-disc rips (CD1, CD2…) are joined into one book.
* **Real chapters.** Chapter markers are read from the files (m4b, MP3 ID3 `CHAP`, mka/ogg). Without markers, each file is a chapter. Previous / next and the media keys move by chapter, and the seek bar shows the current chapter.
* **Your place is never lost.** The position in every book is saved as you listen, so you can switch between books, or to music and back, and resume where you were.
* **Listening controls.** Each book has its own playback speed, with natural pitch. Skip buttons go back 15 s and forward 30 s. The sleep timer can stop after N minutes or at the end of the chapter, and fades out.
* **Your shelf.** "Continue listening", progress and time left for each book, and mark finished / not finished.
* **Works while casting.** Books play on Google Cast speakers too (speed 0.5–2× there), keeping chapters and saved positions.

## Status

| Done | Next |
|---|---|
| Playback through libmpv (all formats), seek, volume, mute | |
| Queue with shuffle and repeat (off / all / one), drag-and-drop files and folders; play next | |
| Mini bar: always on top, scroll for volume, double-click to expand, right-click menu | |
| Settings page: light / dark / system theme, mini bar on top, start as the mini bar | |
| Tray menu, cover art (embedded or `cover.jpg`), session and window positions restored | |
| Library: folders scanned into SQLite, watched for changes; Songs / Artists / Albums views with search and column sorting; right-click menu on tracks and albums (play next, go to artist/album, show in folder); durations read from file headers (MP3, FLAC, Ogg/Opus, M4A, WAV, WMA) | |
| Playlists: create, rename, reorder by dragging, save the queue; M3U/M3U8 import (also by drag-and-drop) and export | |
| Media keys and OS media controls: MPRIS on Linux (desktop widgets, `playerctl`); on Windows the media overlay, Quick Settings and lock screen controls (SMTC, with cover art), falling back to global media-key hotkeys | |
| Single instance; files opened from the file manager or command line play in the running window | |
| Packages: Linux `.deb`, Windows installer with libmpv bundled; GitHub Actions CI and tagged releases | |
| Audiobooks, kept apart from music in their own folders: a folder of files (CD1/CD2… joined up) or an `.m4b` is a book; chapters from markers in the files (m4b, MP3 ID3 CHAP, mka/ogg) or one per file; the place in every book is saved; per-book speed, −15 s / +30 s, previous/next and media keys move by chapter; "Continue listening", progress, finished | |
| Sleep timer (music and books): after N minutes or at the end of the chapter/track, fading out | |
| Google Cast (Chromecast) support: cast to Chromecasts, Google Home / Nest speakers and speaker groups on the LAN (the cast button by the volume); the queue, books, sleep timer and media keys keep working; back to this computer where it left off | |
| Keyboard shortcuts (Space, ←/→, Ctrl+←/→, Ctrl+↑/↓, M, Ctrl+F, Ctrl+Shift+M) and an About & help box (the `?` button, or `?` / F1) with the version | |

See the design plan in `~/.claude/plans/` for the full roadmap.

## Requirements

* Go 1.26+ (with `GOTOOLCHAIN=auto` an older Go downloads it automatically)
* Node 20+, and the Wails CLI: `go install github.com/wailsapp/wails/v3/cmd/wails3@latest`
* **libmpv at run time.** It is loaded dynamically, so builds don't need its headers:
  * Linux: `sudo apt install libmpv2` (Debian/Ubuntu), `dnf install mpv-libs`, or `pacman -S mpv`
  * Windows: put `libmpv-2.dll` next to `katmusic.exe`. Get it from the `mpv-dev-x86_64-*.7z` archive at https://github.com/shinchiro/mpv-winbuild-cmake/releases
* Linux build packages: `sudo apt install libgtk-4-dev libwebkitgtk-6.0-dev`

## Develop

```sh
wails3 dev          # hot-reload dev mode
task test           # Go unit tests
task build          # build for this OS → bin/katmusic
task build:windows-check   # cross-compile bin/katmusic.exe from Linux/WSL (no cgo needed)
task install        # build + install for this OS (see below)
task package:all    # build every package without installing
task linux:package VERSION=x.y.z     # bin/katmusic.deb
task windows:package VERSION=x.y.z   # bin/katMusic-amd64-installer.exe (needs makensis and 7z)
```

All builds pass the `nocgo` tag (set in `Taskfile.yml`). With it, `go-mpv` loads libmpv at run time through purego instead of linking against it. Wails itself still uses cgo on Linux. To run plain `go` commands yourself, add `-tags nocgo`.

The version shown in About comes from the build (`-ldflags "-X main.version=…"`, set from `VERSION` in the Taskfiles; dev builds show `…-dev`).

## Packaging and releases

* **Linux `.deb`** (Ubuntu 24.04+ / Debian 13+): depends on `libmpv2`, GTK 4 and WebKitGTK 6. It installs `/usr/bin/katmusic` and a menu entry that also opens audio files.
* **Windows installer** (NSIS): installs per user into `%LocalAppData%\Programs\katMusic` with no admin prompt. Pass `INSTALL_SCOPE=machine` for Program Files. It bundles `libmpv-2.dll`, which `scripts/fetch-libmpv.sh` downloads from a pinned shinchiro release and checks against GitHub's SHA-256. To update it, change the tag in that script. Uninstalling keeps the library and settings.
* Both can be built on Linux/WSL, because the Windows build needs no cgo: `sudo apt install nsis p7zip-full`.
* **`task install`** builds and installs for the OS it runs on:
  * Linux: installs the `.deb` with `sudo apt` (so it asks for your password).
  * WSL: installs the Linux `.deb` *and* the Windows app. The Windows installer runs silently through interop, and closes a running Windows katMusic first. If one half fails, the other is still installed, and a summary at the end says which worked. It also adds `~/.local/bin/katmusic-win`, which opens the Windows app from the WSL shell: `katmusic-win ~/Music/song.mp3` turns Linux paths into Windows paths and sends them to the open window if there is one.
  * Windows: runs the installer silently (per user).
* **Installing a published release instead of building:** `task install RELEASE=v0.1.0`, or `task install:release` for the latest. `scripts/fetch-release.sh` downloads the `.deb` and the Windows installer into `bin/release/<tag>/` and checks them against the release's `SHA256SUMS.txt` before anything is installed.
* **CI** (`.github/workflows/ci.yml`): every push and PR runs vet (Linux and Windows), the tests and svelte-check, then builds both packages as workflow artifacts. Pushing a `v*` tag (for example `git tag v0.2.0 && git push --tags`) publishes them in a GitHub release, with the version taken from the tag.
* The icon's source is `build/appicon.svg`. `task icon` renders it to `build/appicon.png` and the About box's 96 px copy (`scripts/make-icon.sh`: headless Edge on WSL, or Chromium; needs Pillow), then regenerates `icon.ico`.
* License: MIT (`LICENSE`). Bundled third-party software is listed in `THIRD_PARTY_NOTICES.txt`.

## Testing the Windows media controls

`internal/media/smtc_windows_test.go` registers with the real Windows media controls. It reads them back through the session manager the overlay uses, and presses Pause and Next. From WSL:

```sh
T=$(wslpath -u "$(cmd.exe /d /c 'echo %TEMP%' 2>/dev/null | tr -d '\r')")
GOOS=windows CGO_ENABLED=0 go test -c -tags nocgo -o "$T/media.test.exe" ./internal/media/
cd /mnt/c && KATMUSIC_SMTC_TEST=1 WSLENV=KATMUSIC_SMTC_TEST "$T/media.test.exe" -test.run SMTC -test.v
```

## Layout

```
main.go                 app, the two windows, tray, mini-bar context menu
services/               APIs bound to the frontend: PlayerService (+ sleep timer, casting and its file server), UIService, LibraryService,
                        PlaylistService, BookService (audiobooks: hooks into the player for chapters/progress);
                        /art handler, MediaBridge (player → OS media controls), opening files from args
internal/cast/          Google Cast sender: mDNS discovery, the Cast V2 protocol, an Engine that plays on a speaker
internal/media/         MPRIS D-Bus server (Linux); SMTC through raw WinRT COM, media-key hotkey fallback (Windows)
internal/player/        libmpv wrapper (audio only, property events); a silent prober that reads chapters
internal/queue/         play order, shuffle, repeat
internal/meta/          tag reading, durations from headers, audio file detection, folder expansion
internal/config/        settings + session JSON in the user config dir
internal/library/       SQLite index (library.db), scanner, fsnotify watcher, queries, playlists, audiobooks
internal/playlist/      M3U/M3U8 reading and writing
frontend/src/           Svelte UI: FullView, MiniBar (window loaded at /#/mini)
frontend/bindings/      generated TS bindings (wails3 generate bindings)
build/                  icons, .desktop/nfpm (Linux), NSIS installer + version info (Windows)
scripts/                fetch-libmpv.sh, fetch-release.sh, install.sh, make-icon.sh
```

## Casting to Chromecasts and Google speakers (Google Cast)

katMusic is a Google Cast sender: it plays on any Cast receiver on your network. The cast button in the now-playing bar lists the Google Cast devices on your network: Google Home / Nest speakers, speaker groups from the Google Home app (to play in several rooms) and Chromecasts. A Cast speaker fetches what it plays, so while casting katMusic serves the queued files over HTTP on your LAN address. It serves only queued files, under random links. The speaker plays MP3, FLAC, Ogg/Vorbis, Opus, M4A/AAC and WAV. WMA, APE, WavPack and AIFF files are skipped, and so is ALAC in `.m4a`, which the speaker refuses. There's a short gap between tracks, because the speaker plays one file at a time.

The computer and the speakers must be on the same network, and the firewall must let the speakers connect in. On Windows, allow katMusic on private networks when Windows asks, the first time you cast. A machine-wide install (`INSTALL_SCOPE=machine`) adds that rule itself. On Linux with `ufw`, allow incoming connections from your LAN. Under WSL2 the speakers can't be found or reach the app unless `networkingMode=mirrored` is set; test casting from Windows or a Linux machine instead.

To test casting against real speakers from WSL, build the cast tests for Windows and run them there (libmpv must sit beside the exe). `KATMUSIC_CAST_TEST=1` lists the devices found. `KATMUSIC_CAST_PLAY="<speaker name>"` plays a 3-second tone on that speaker at its current volume:

```sh
T=$(wslpath -u "$(cmd.exe /d /c 'echo %TEMP%' 2>/dev/null | tr -d '\r')")
GOOS=windows CGO_ENABLED=0 go test -c -tags nocgo -o "$T/cast.test.exe" ./internal/cast/
cp build/windows/libmpv/libmpv-2.dll "$T/"
cd /mnt/c && KATMUSIC_CAST_TEST=1 WSLENV=KATMUSIC_CAST_TEST "$T/cast.test.exe" -test.run Live -test.v
```

## Mini bar and Linux/Wayland

Wayland compositors (GNOME, KDE) ignore "always on top" requests from apps. When katMusic finds both `WAYLAND_DISPLAY` and `DISPLAY`, it sets `GDK_BACKEND=x11`, so it runs under XWayland and the mini bar can stay on top. To keep native Wayland, set `KATMUSIC_WAYLAND=1`; you can then pin the bar with your compositor's "Keep above others" window option.

Settings live in `~/.config/katMusic/config.json` on Linux and `%AppData%\katMusic\config.json` on Windows.

On WSL, folders under `/mnt/c/...` don't report file changes. Use **Rescan** in the Folders view after adding music there.
