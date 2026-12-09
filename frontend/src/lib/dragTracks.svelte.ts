// Dragging tracks onto drop targets (sidebar playlists, "Now playing").
//
// Pointer events rather than HTML5 drag-and-drop: Wails' file-drop support
// listens for native drags, and pointer events also let rows unmount while the
// virtual list scrolls without breaking the drag.
//
// Drop targets are elements with data-drop="playlist:<id>" or data-drop="queue".
import { PlayerService } from "../../bindings/katmusic/services";
import type { Track as QueueTrack } from "../../bindings/katmusic/internal/queue/models";
import { call, showNotice } from "./player.svelte";
import { addToPlaylist } from "./playlists.svelte";

type Source = () => QueueTrack[] | Promise<QueueTrack[]>;

export const drag = $state({
  active: false,
  x: 0,
  y: 0,
  label: "",
  /** The data-drop value under the pointer, or "". */
  target: "",
});

let pending: { source: Source; x0: number; y0: number } | null = null;

const THRESHOLD = 6; // px of movement before a press becomes a drag

/** Call from a row's pointerdown. Presses on buttons inside the row are ignored. */
export function startTrackDrag(e: PointerEvent, source: Source, label: string) {
  if (e.button !== 0) return;
  const control = (e.target as Element).closest("button, input, .handle");
  if (control && control !== e.currentTarget) return;
  pending = { source, x0: e.clientX, y0: e.clientY };
  drag.label = label;
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", up, { once: true });
  window.addEventListener("pointercancel", cancel, { once: true });
}

function move(e: PointerEvent) {
  if (!pending) return;
  if (!drag.active) {
    if (Math.hypot(e.clientX - pending.x0, e.clientY - pending.y0) < THRESHOLD) return;
    drag.active = true;
    document.documentElement.classList.add("dragging-tracks");
    window.getSelection()?.removeAllRanges();
  }
  drag.x = e.clientX;
  drag.y = e.clientY;
  const el = document.elementFromPoint(e.clientX, e.clientY)?.closest("[data-drop]");
  drag.target = el?.getAttribute("data-drop") ?? "";
}

async function up() {
  const wasActive = drag.active;
  const target = drag.target;
  const source = pending?.source;
  cleanup();
  if (!wasActive) return;
  // a drag shouldn't also count as a click on whatever it ended over
  const swallow = (ev: Event) => {
    ev.stopPropagation();
    ev.preventDefault();
  };
  window.addEventListener("click", swallow, { capture: true, once: true });
  setTimeout(() => window.removeEventListener("click", swallow, { capture: true }), 0);

  if (!target || !source) return;
  const tracks = await source();
  if (!tracks.length) return;
  if (target === "queue") {
    call(PlayerService.EnqueueTracks(tracks));
    showNotice(`Queued ${tracks.length === 1 ? `“${tracks[0].title}”` : `${tracks.length} tracks`}`);
  } else if (target.startsWith("playlist:")) {
    addToPlaylist(Number(target.slice("playlist:".length)), tracks);
  }
}

function cancel() {
  cleanup();
}

function cleanup() {
  window.removeEventListener("pointermove", move);
  window.removeEventListener("pointerup", up);
  window.removeEventListener("pointercancel", cancel);
  document.documentElement.classList.remove("dragging-tracks");
  pending = null;
  drag.active = false;
  drag.target = "";
}

export function toQueueTrack(t: { path: string; title: string; artist: string; album: string; duration: number }): QueueTrack {
  return { path: t.path, title: t.title, artist: t.artist, album: t.album, duration: t.duration };
}
