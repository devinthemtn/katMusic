// Library state shared by the library views.
import type { Sort } from "./sortTracks";
import { Events } from "@wailsio/runtime";
import { LibraryService, PlayerService } from "../../bindings/katmusic/services";
import type { Progress, Track as LibTrack } from "../../bindings/katmusic/internal/library/models";
import type { Track as QueueTrack } from "../../bindings/katmusic/internal/queue/models";
import { LibraryChanged, LibraryScan } from "../../bindings/events";
import { call } from "./player.svelte";

export type View =
  | { kind: "queue" }
  | { kind: "songs" }
  | { kind: "favorites" }
  | { kind: "artists" }
  | { kind: "artist"; name: string }
  | { kind: "albums" }
  | { kind: "album"; artist: string; title: string }
  | { kind: "playlist"; id: number }
  | { kind: "folders" }
  | { kind: "books" }
  | { kind: "book"; id: number }
  | { kind: "bookfolders" }
  | { kind: "settings" };

// The artist shown for a compilation (library.VariousArtists in Go). It has
// no artist page of its own: its tracks are by their own artists.
export const VARIOUS = "Various Artists";

export const lib = $state({
  /** Bumped whenever the index changes; views re-query when it does. */
  version: 0,
  count: 0,
  folders: [] as string[],
  scan: { running: false, folder: "", found: 0, done: 0, total: 0, removed: 0 } as Progress,
  view: { kind: "songs" } as View,
  search: "",
  /** Column sort per view (null = library order); kept while the app runs. */
  sort: { songs: null, artist: null } as Record<"songs" | "artist", Sort>,
});

let started = false;

export function startLibrarySync() {
  if (started) return;
  started = true;
  Events.On(LibraryChanged, () => {
    lib.version++;
    refreshMeta();
  });
  Events.On(LibraryScan, (ev) => {
    lib.scan = ev.data;
  });
  LibraryService.ScanStatus().then((p) => {
    lib.scan = p;
  });
  refreshMeta().then(() => {
    if (lib.count === 0 && lib.folders.length === 0) lib.view = { kind: "folders" };
  });
}

async function refreshMeta() {
  const [count, folders] = await Promise.all([LibraryService.Count(), LibraryService.Folders()]);
  lib.count = count;
  lib.folders = folders ?? [];
}

const navStack: View[] = [];

/** Navigate to view. Sidebar navigation passes root=true, which clears the back stack. */
export function go(view: View, root = false) {
  if (root) navStack.length = 0;
  else navStack.push(lib.view);
  lib.view = view;
}

export function back() {
  lib.view = navStack.pop() ?? { kind: "songs" };
}

export function toQueue(t: LibTrack): QueueTrack {
  return { path: t.path, title: t.title, artist: t.artist, album: t.album, duration: t.duration };
}

/** Replace the queue with tracks and start at index i. */
export function playFrom(tracks: LibTrack[], i: number) {
  call(PlayerService.PlayTracks(tracks.map(toQueue), i));
}

export function enqueue(tracks: LibTrack[]) {
  call(PlayerService.EnqueueTracks(tracks.map(toQueue)));
}
