// Starred songs, by path. The set is shared by every track list, the
// now-playing bar and the Favorites view.
import { Events } from "@wailsio/runtime";
import { SvelteSet } from "svelte/reactivity";
import { LibraryService } from "../../bindings/katmusic/services";
import { FavoritesChanged } from "../../bindings/events";
import { showError } from "./player.svelte";
import { lib } from "./library.svelte";
import { bk } from "./books.svelte";

export const fav = $state({
  paths: new SvelteSet<string>(),
  /** Bumped on every change; the Favorites view re-queries when it does. */
  version: 0,
});

let started = false;
export function startFavoriteSync() {
  if (started) return;
  started = true;
  Events.On(FavoritesChanged, () => {
    fav.version++;
    refresh();
  });
  refresh();
}

function refresh() {
  LibraryService.FavoritePaths()
    .then((p) => {
      const next = new Set(p ?? []);
      for (const x of [...fav.paths]) if (!next.has(x)) fav.paths.delete(x);
      for (const x of next) fav.paths.add(x);
    })
    .catch(showError);
}

export const isFav = (path: string) => fav.paths.has(path);

const under = (path: string, dir: string) =>
  path.length > dir.length && path.startsWith(dir) && (path[dir.length] === "/" || path[dir.length] === "\\" || /[\\/]$/.test(dir));

/**
 * Whether path can be a favorite: a song in a music folder, not an audiobook
 * file or a file opened from elsewhere (the Favorites view lists library
 * songs only).
 */
export const canFav = (path: string) => lib.folders.some((d) => under(path, d)) && !bk.folders.some((d) => under(path, d));

/** Stars or unstars paths, updating the stars at once. */
export async function setFav(paths: string[], on: boolean) {
  paths = paths.filter((p) => !on || canFav(p));
  if (!paths.length) return;
  for (const p of paths) on ? fav.paths.add(p) : fav.paths.delete(p);
  try {
    await LibraryService.SetFavorites(paths, on);
  } catch (e) {
    showError(e);
    refresh();
  }
}

export const toggleFav = (path: string) => setFav([path], !isFav(path));
