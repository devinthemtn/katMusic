// Playlist list state, plus the small dialogs and the "add to playlist" picker.
import { Events } from "@wailsio/runtime";
import { PlaylistService } from "../../bindings/katmusic/services";
import type { Playlist } from "../../bindings/katmusic/internal/library/models";
import type { Track as QueueTrack } from "../../bindings/katmusic/internal/queue/models";
import { PlaylistsChanged } from "../../bindings/events";
import { go } from "./library.svelte";
import { showError, showNotice } from "./player.svelte";

export const pl = $state({
  lists: [] as Playlist[],
  /** Bumped on every change; a playlist view re-queries when it does. */
  version: 0,
});

let started = false;
export function startPlaylistSync() {
  if (started) return;
  started = true;
  Events.On(PlaylistsChanged, () => {
    pl.version++;
    refresh();
  });
  refresh();
}

function refresh() {
  PlaylistService.List()
    .then((l) => {
      pl.lists = l ?? [];
    })
    .catch(showError);
}

// ---- dialogs ----

type DialogState =
  | { kind: "prompt"; title: string; value: string; ok: string; resolve: (v: string | null) => void }
  | { kind: "confirm"; title: string; message: string; ok: string; danger: boolean; resolve: (v: boolean) => void }
  | { kind: "names"; title: string; name: string; author: string; edited: boolean; resolve: (v: BookNames | "auto" | null) => void };

/** A book's title and author as the user typed them. */
export type BookNames = { name: string; author: string };

export const dialog = $state({ current: null as DialogState | null });

export function askName(title: string, value = "", ok = "Save"): Promise<string | null> {
  return new Promise((resolve) => {
    dialog.current = { kind: "prompt", title, value, ok, resolve };
  });
}

export function confirmAction(title: string, message: string, ok = "OK", danger = false): Promise<boolean> {
  return new Promise((resolve) => {
    dialog.current = { kind: "confirm", title, message, ok, danger, resolve };
  });
}

/**
 * Asks for a book's title and author. Resolves with the names, "auto" to go
 * back to the automatic ones (offered when edited), or null if cancelled.
 */
export function askBookNames(title: string, name: string, author: string, edited: boolean): Promise<BookNames | "auto" | null> {
  return new Promise((resolve) => {
    dialog.current = { kind: "names", title, name, author, edited, resolve };
  });
}

// ---- add-to-playlist picker ----

export const picker = $state({
  open: false,
  x: 0,
  y: 0,
  tracks: [] as QueueTrack[],
});

/** Open the picker next to the element that was clicked. */
/** Opens the "add to playlist" menu below a button, or at a point (a right-click). */
export function pickPlaylist(anchor: Element | { x: number; y: number }, tracks: QueueTrack[]) {
  picker.tracks = tracks;
  if (anchor instanceof Element) {
    const r = anchor.getBoundingClientRect();
    picker.x = r.right;
    picker.y = r.bottom + 4;
  } else {
    picker.x = anchor.x + 240; // the menu's right edge: open rightwards
    picker.y = anchor.y;
  }
  picker.open = true;
}

export async function addToPlaylist(id: number, tracks: QueueTrack[]) {
  try {
    await PlaylistService.Add(id, tracks);
    const name = pl.lists.find((p) => p.id === id)?.name ?? "playlist";
    showNotice(`Added ${tracks.length === 1 ? `“${tracks[0].title}”` : `${tracks.length} tracks`} to ${name}`);
  } catch (e) {
    showError(e);
  }
}

export async function newPlaylistWith(tracks: QueueTrack[]) {
  const name = await askName("New playlist", "", "Create");
  if (name === null) return;
  try {
    await PlaylistService.CreateWith(name, tracks);
  } catch (e) {
    showError(e);
  }
}

export async function createPlaylist() {
  const name = await askName("New playlist", "", "Create");
  if (name === null) return;
  try {
    const id = await PlaylistService.Create(name);
    go({ kind: "playlist", id }, true);
  } catch (e) {
    showError(e);
  }
}

export async function importPlaylists() {
  try {
    const id = await PlaylistService.Import();
    if (id) go({ kind: "playlist", id }, true);
  } catch (e) {
    showError(e);
  }
}
