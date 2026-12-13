# katMusic

**A fast, good-looking music and audiobook player for Windows and Linux.**

* 🎛️ **A floating mini bar.** One click shrinks katMusic to a 340×32 strip that stays above other windows, small enough to sit on another window's title bar.
* 📚 **A real audiobook mode.** Chapters, a saved place in every book, per-book speed and a sleep timer, kept apart from your music.
* 📡 **Google Cast support.** Play on Chromecasts, Google Home / Nest speakers and whole-house speaker groups, and bring playback back to the computer where it left off.
* 🎵 **Plays nearly everything.** MP3, FLAC, Ogg/Vorbis, Opus, M4A/AAC, ALAC, WAV, AIFF, WMA, APE, WavPack and MKA, through [libmpv](https://mpv.io).
* 🖥️ **Feels native.** Media keys, the Windows media overlay and lock screen, Linux desktop widgets (MPRIS), a tray icon, and light / dark themes.

Free and open source (MIT).

## Install

Download the latest release from **[GitHub Releases](https://github.com/devinthemtn/katMusic/releases/latest)**.

### Windows 10 / 11

1. Open the **[latest release](https://github.com/devinthemtn/katMusic/releases/latest)** (or browse [all releases](https://github.com/devinthemtn/katMusic/releases)).
2. Under **Assets**, download `katMusic-<version>-windows-x64-setup.exe`.
3. Run it. If SmartScreen warns you, see [Windows prompts](#windows-prompts) below.
4. The installer puts katMusic in `%LocalAppData%\Programs\katMusic` for your account only, with no admin prompt. It also adds Start menu and desktop shortcuts.
5. Open **katMusic** from the Start menu and add your music folders under **Settings → Library**.

katMusic is added to **Open with** for audio files (MP3, FLAC, M4A/M4B, Ogg, Opus, WAV, WMA and more) and M3U playlists. To make it the default player, go to **Settings → Apps → Default apps → katMusic** and choose the file types. You can also select several files in File Explorer and open them together: they're all queued.

You don't need to install anything else. libmpv, which does the playback, comes with the installer. katMusic also needs the Microsoft WebView2 Runtime. Windows 11 and any up-to-date Windows 10 already have it, and if it's missing the installer downloads and installs it, which needs an internet connection.

To update, install the new version over the old one. A running katMusic is closed first. Your library and settings stay in place. katMusic tells you when a new version is out (see [Updates](#updates)).

To uninstall, go to **Settings → Apps**. Your library and settings stay in place.

#### Windows prompts

Windows may show two prompts. Both are expected:

* **"Windows protected your PC" (SmartScreen)** when you run the installer. It appears because the installer isn't code-signed yet. Click **More info**, then **Run anyway**.
* **"Windows Defender Firewall has blocked some features of this app"** the first time you cast to a Chromecast or Google speaker. Speakers download the music from katMusic, so it needs to accept connections on your network. Tick **Private networks** and click **Allow access**. You don't need to allow public networks. If you clicked Cancel by mistake, casting won't work until you allow katMusic under **Windows Security → Firewall & network protection → Allow an app through firewall**.

### Ubuntu / Debian

The `.deb` is for Ubuntu 24.04 or later, and Debian 13 or later.

```sh
sudo apt install ./katmusic_<version>_amd64.deb
```

apt pulls in what it needs (libmpv2, GTK 4, WebKitGTK 6). katMusic shows up in your app menu and can open audio files from the file manager. Remove it with `sudo apt remove katmusic`.

### Checking the download

Each release has a `SHA256SUMS.txt`. Check your download against it with `sha256sum -c SHA256SUMS.txt --ignore-missing` on Linux, or `Get-FileHash <file>` in PowerShell.

### Other Linux distributions

Build from source (see [Building from source](#building-from-source)). At run time katMusic needs libmpv: `dnf install mpv-libs` on Fedora, or `pacman -S mpv` on Arch.

### From a clone of this repository

[Task](https://taskfile.dev) installs on whichever OS you run it on:

| Command | What it does |
|---|---|
| `task install` | Builds and installs: the `.deb` on Linux (through `sudo apt`), the silent per-user installer on Windows |
| `task install:release` | Installs the latest published release instead of building, after checking it against `SHA256SUMS.txt` |
| `task install RELEASE=v0.4.0` | Installs a particular release |

**On WSL, `task install` installs both apps:** the Linux `.deb`, and the Windows app through interop. It closes a running Windows katMusic first. If one half fails the other still installs, and a summary says which worked. It also adds a `katmusic-win` command, which opens the Windows app from the WSL shell: `katmusic-win ~/Music/album` turns Linux paths into Windows paths and sends them to the open window.

## Features

### The mini bar

Click the mini-bar button, or press `Ctrl+Shift+M`, and the window glides down into a 340×32 bar with the cover, the scrolling title, the controls and a thin seek line. It stays on top, so it can sit on another window's title bar or the edge of the screen.

* Scroll on it to change the volume. Double-click to go back to the full window.
* Right-click for play/pause, next, previous, "always on top" and quit.
* In Settings you can start in the mini bar, turn off "always on top", or turn off the animation.

### Audiobooks

Audiobooks get their own mode, not just a playlist of long tracks:

* **Kept apart from music.** Books come from their own folders and never mix into the music library. A book always plays in order, and music's shuffle and repeat settings come back when music plays again.
* **A book is a book, however it's stored.** It can be a single `.m4b`, or a folder of files. Multi-disc rips (CD1, CD2…) are joined into one book.
* **Real chapters.** Chapter markers are read from the files (m4b, MP3 ID3 `CHAP`, mka/ogg). Without markers, each file is a chapter. Previous / next and the media keys move by chapter, and the seek bar shows the current chapter.
* **Your place is never lost.** The position in every book is saved as you listen, so you can switch between books, or to music and back, and resume where you were.
* **Listening controls.** Each book has its own playback speed, with natural pitch. Skip buttons go back 15 s and forward 30 s. The sleep timer can stop after N minutes or at the end of the chapter, and fades out.
* **Your shelf.** "Continue listening", progress and time left for each book, and mark finished / not finished. Browse as covers, or by author and series: authors open into their series, series into their books, in reading order.
* **Clean titles.** When a series' tags are a mess, its books are named from their folders ("Amber Book 08 - Sign of Chaos" rather than a tag saying "Amber 06"). Right-click a book to set its title and author yourself.
* **Works while casting.** Books play on Google Cast speakers too (speed 0.5–2× there), keeping chapters and saved positions.

Add audiobook folders under **Settings → Library**, or on the Audiobooks page.

### Casting to Chromecasts and Google speakers (Google Cast)

The cast button next to the volume lists the Google Cast devices on your network: Google Home and Nest speakers, Chromecasts, and the speaker groups you made in the Google Home app (to play in several rooms at once). Pick one and playback moves there, keeping the track, position and pause state.

While casting, everything still controls the speaker: the queue, audiobooks and their chapters, the sleep timer, volume and the media keys. Choose **This computer** to bring playback back where it left off. If the speaker drops off the network, or someone casts something else to it, katMusic pauses on the computer instead.

Things to know:

* The computer and the speakers must be on the same network. A Cast speaker downloads what it plays, so while casting katMusic serves the queued files over HTTP on your LAN address. It serves only queued files, under random links.
* Speakers play MP3, FLAC, Ogg/Vorbis, Opus, M4A/AAC and WAV. WMA, APE, WavPack and AIFF files are skipped with a message, and so is ALAC in `.m4a`, which speakers refuse.
* There's a short gap between tracks, because the speaker plays one file at a time.
* Firewalls: on Windows, allow katMusic on private networks when asked (see [Windows prompts](#windows-prompts)). A machine-wide install (`INSTALL_SCOPE=machine`) adds that rule itself. On Linux with `ufw`, allow incoming connections from your LAN.

### Library and playlists

* Add music folders and they're scanned into a local index (SQLite) and watched for changes.
* Songs, Artists, Albums and Folders views, with search and sortable columns. Cover art comes from the files or a `cover.jpg` / `folder.jpg`.
* Right-click tracks and albums: play next, add to a playlist, go to the artist or album, show in folder. Shift- and Ctrl-click select several tracks.
* A queue with shuffle and repeat (off / all / one). Drag files and folders onto the window to play them, or onto a playlist to add them.
* Playlists: create, rename, reorder by dragging, save the queue as a playlist. M3U/M3U8 import (drag-and-drop works too) and export.
* Opening files from the file manager or the command line plays them in the running window. An opened M3U plays without being added to your playlists; drag it onto the window, or use Import, to keep it.

### Desktop integration

* **Windows:** media keys, and the media overlay, Quick Settings and lock-screen controls with cover art.
* **Linux:** MPRIS, so desktop media widgets, media keys and `playerctl` control katMusic.
* A tray icon with a menu. The session (queue, position) and window positions are restored at start.
* Light, dark or follow-the-system theme.

### Keyboard shortcuts

| Keys | Action |
|---|---|
| `Space` | Play / pause |
| `←` / `→` | Back / forward 5 s (books: 15 s / 30 s) |
| `Ctrl+←` / `Ctrl+→` | Previous / next track (books: chapter) |
| `Ctrl+↑` / `Ctrl+↓` | Volume up / down |
| `M` | Mute |
| `Ctrl+F` | Search |
| `Ctrl+Shift+M` | Switch to the mini bar |
| `Ctrl+A`, `Enter`, `Delete`, `Esc` | In track lists: select all, play, remove (queue and playlists), clear the selection |
| `?` or `F1` | Help and About |

### Updates

Once a day, katMusic asks GitHub for the latest release. When there's a newer one, the sidebar shows **Update available**, and Settings links to the release page. Nothing is downloaded or installed for you. This is the only network request katMusic makes on its own; turn it off under **Settings → Updates**, where **Check now** checks right away.

## Notes for Linux and WSL

* **Wayland:** compositors (GNOME, KDE) ignore "always on top" requests from apps. When katMusic finds both `WAYLAND_DISPLAY` and `DISPLAY`, it runs under XWayland (`GDK_BACKEND=x11`) so the mini bar can stay on top. To keep native Wayland, set `KATMUSIC_WAYLAND=1`, then pin the bar with your compositor's "Keep above others" window option.
* **WSL:** folders under `/mnt/c/...` don't report file changes, so use **Rescan** in the Folders view after adding music there. In WSL2's default (NAT) networking, speakers can't be found or reach the app: cast from the Windows app, or set `networkingMode=mirrored`.
* **Settings** live in `~/.config/katMusic/config.json` on Linux and `%AppData%\katMusic\config.json` on Windows.

## Building from source

katMusic is written in Go with [Wails v3](https://v3.wails.io) (a Svelte + TypeScript UI) and plays through libmpv.

**You need:**

* Go 1.26+ (with `GOTOOLCHAIN=auto`, an older Go downloads it automatically)
* Node 20+, [Task](https://taskfile.dev), and the Wails CLI: `go install github.com/wailsapp/wails/v3/cmd/wails3@latest`
* On Linux: `sudo apt install libgtk-4-dev libwebkitgtk-6.0-dev`
* **libmpv at run time.** It is loaded dynamically, so builds don't need its headers.
  * Linux: `sudo apt install libmpv2`, `dnf install mpv-libs`, or `pacman -S mpv`
  * Windows: `libmpv-2.dll` next to `katmusic.exe`. `task windows:fetch:libmpv` downloads the pinned build, or get the `mpv-dev-x86_64-*.7z` archive from [shinchiro's builds](https://github.com/shinchiro/mpv-winbuild-cmake/releases).

**Then:**

```sh
wails3 dev          # hot-reload dev mode
task test           # Go unit tests
task build          # build for this OS → bin/katmusic
task build:windows-check   # cross-compile bin/katmusic.exe from Linux/WSL (no cgo needed)
task package:all    # build every package without installing
task linux:package VERSION=x.y.z     # bin/katmusic.deb
task windows:package VERSION=x.y.z   # bin/katMusic-amd64-installer.exe (needs makensis and 7z)
```

All builds pass the `nocgo` tag (set in `Taskfile.yml`). With it, `go-mpv` loads libmpv at run time through purego instead of linking against it. Wails itself still uses cgo on Linux. To run plain `go` commands yourself, add `-tags nocgo`.

The version shown in About comes from the build (`-ldflags "-X main.version=…"`, set from `VERSION` in the Taskfiles; dev builds show `…-dev`).

### Packaging and releases

* **Linux `.deb`:** depends on `libmpv2`, GTK 4 and WebKitGTK 6. It installs `/usr/bin/katmusic` and a menu entry that also opens audio files.
* **Windows installer (NSIS):** per user by default. Pass `INSTALL_SCOPE=machine` for Program Files, plus a firewall rule for casting. It bundles `libmpv-2.dll`, which `scripts/fetch-libmpv.sh` downloads from a pinned shinchiro release and checks against a pinned SHA-256. To update it, run the script with the new tag (it checks GitHub's digest and prints the hash), then pin that tag and hash in the script.
* Both packages build on Linux/WSL, because the Windows build needs no cgo: `sudo apt install nsis p7zip-full`.
* **winget:** `scripts/winget-manifests.sh [tag]` writes a release's manifests into `bin/winget/manifests/…` in winget-pkgs' layout; check them with `winget validate --manifest <folder>`. After the first version is accepted into [winget-pkgs](https://github.com/microsoft/winget-pkgs), CI's `winget` job opens the pull request for each new tag with [komac](https://github.com/russellbanks/Komac). It needs a `WINGET_TOKEN` secret: a classic token with the `public_repo` scope, from the account that has a fork of winget-pkgs. Without the secret the job is skipped.
* **CI** (`.github/workflows/ci.yml`): every push and PR runs vet (Linux and Windows), the tests and svelte-check, then builds both packages as workflow artifacts. Pushing a `v*` tag publishes them in a GitHub release with `SHA256SUMS.txt`, with the version taken from the tag.
* **Releasing:** bump the `VERSION` default in `Taskfile.yml`, commit and push, wait for CI, then push an annotated tag `vX.Y.Z`.
* **Icon:** the source is `build/appicon.svg`. `task icon` renders it to `build/appicon.png` and the About box's 96 px copy (`scripts/make-icon.sh`: headless Edge on WSL, or Chromium; needs Pillow), then regenerates `icon.ico`.

### Testing against real hardware from WSL

Some tests talk to real Windows features or devices and are skipped unless asked for. Build them for Windows and run them there:

```sh
T=$(wslpath -u "$(cmd.exe /d /c 'echo %TEMP%' 2>/dev/null | tr -d '\r')")

# Windows media controls: registers, reads them back, presses Pause and Next
GOOS=windows CGO_ENABLED=0 go test -c -tags nocgo -o "$T/media.test.exe" ./internal/media/
cd /mnt/c && KATMUSIC_SMTC_TEST=1 WSLENV=KATMUSIC_SMTC_TEST "$T/media.test.exe" -test.run SMTC -test.v

# Google Cast: lists the devices found (libmpv must sit beside the exe)
GOOS=windows CGO_ENABLED=0 go test -c -tags nocgo -o "$T/cast.test.exe" ./internal/cast/
cp build/windows/libmpv/libmpv-2.dll "$T/"
cd /mnt/c && KATMUSIC_CAST_TEST=1 WSLENV=KATMUSIC_CAST_TEST "$T/cast.test.exe" -test.run Live -test.v
```

With `KATMUSIC_CAST_PLAY="<speaker name>"` (and `WSLENV=KATMUSIC_CAST_PLAY`) instead, the cast test plays a 3-second tone on that speaker at its current volume.

### Code layout

```
main.go                 app, the two windows, tray, mini-bar context menu
services/               APIs bound to the frontend: PlayerService (+ sleep timer, casting and its file server), UIService,
                        LibraryService, PlaylistService, BookService (audiobooks: hooks into the player for chapters/progress);
                        /art handler, MediaBridge (player → OS media controls), opening files from args
internal/cast/          Google Cast sender: mDNS discovery, the Cast V2 protocol, an Engine that plays on a speaker
internal/media/         MPRIS D-Bus server (Linux); SMTC through raw WinRT COM, media-key hotkey fallback (Windows)
internal/player/        libmpv wrapper (audio only, property events), the Engine interface; a silent prober that reads chapters
internal/queue/         play order, shuffle, repeat
internal/meta/          tag reading, durations from headers, audio file detection, folder expansion
internal/config/        settings + session JSON in the user config dir
internal/library/       SQLite index (library.db), scanner, fsnotify watcher, queries, playlists, audiobooks
internal/playlist/      M3U/M3U8 reading and writing
frontend/src/           Svelte UI: FullView, MiniBar (window loaded at /#/mini)
frontend/bindings/      generated TS bindings (wails3 generate bindings)
build/                  icons, .desktop/nfpm (Linux), NSIS installer (katmusic.nsh: file types, closing a running app) + version info (Windows)
scripts/                fetch-libmpv.sh, fetch-release.sh, install.sh, make-icon.sh, winget-manifests.sh
```

## License

MIT (see `LICENSE`). Bundled third-party software (libmpv and its dependencies) is listed in `THIRD_PARTY_NOTICES.txt`.
