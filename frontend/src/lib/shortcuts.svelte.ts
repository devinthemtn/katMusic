// Keyboard shortcuts of the full window, and the list the help box shows.
import { PlayerService, UIService } from "../../bindings/katmusic/services";
import { call, inBook, player } from "./player.svelte";
import { menu } from "./contextMenu.svelte";
import { dialog } from "./playlists.svelte";
import { details } from "./details.svelte";

export const help = $state({ open: false });

const isMac = typeof navigator !== "undefined" && /Mac/i.test(navigator.platform);
export const mod = isMac ? "⌘" : "Ctrl";

/** Shown in the help box, in groups. */
export const shortcutGroups: { title: string; keys: [string, string][] }[] = [
  {
    title: "Playback",
    keys: [
      ["Space", "Play / pause"],
      ["← / →", "Back / forward 5 s (books: 15 s / 30 s)"],
      [`${mod} ← / ${mod} →`, "Previous / next track (books: chapter)"],
      [`${mod} ↑ / ${mod} ↓`, "Volume up / down"],
      ["M", "Mute"],
    ],
  },
  {
    title: "Window",
    keys: [
      [`${mod} F`, "Search"],
      [`${mod} Shift M`, "Switch to the mini bar"],
      ["? or F1", "This help"],
    ],
  },
  {
    title: "Track lists",
    keys: [
      ["Click, Shift / Ctrl click", "Select tracks"],
      [`${mod} A`, "Select all"],
      ["Enter / double-click", "Play"],
      ["☆ on a row", "Add to favorites"],
      ["Delete", "Remove (queue and playlists)"],
      ["Esc", "Clear the selection"],
    ],
  },
];

function typing(t: EventTarget | null): boolean {
  const el = t as HTMLElement | null;
  return !!el && (el.isContentEditable || !!el.closest("input, textarea, select"));
}

/** Window keydown handler for the full view. */
export function onShortcut(e: KeyboardEvent) {
  if (e.defaultPrevented || menu.open || dialog.current || details.path) return;
  if (help.open) {
    if (e.key === "Escape" || e.key === "F1" || e.key === "?") {
      e.preventDefault();
      help.open = false;
    }
    return;
  }
  const ctrl = e.ctrlKey || e.metaKey;
  if (ctrl && e.key.toLowerCase() === "f") {
    const search = document.querySelector<HTMLInputElement>('input[type="search"]');
    if (search) {
      e.preventDefault();
      search.focus();
      search.select();
    }
    return;
  }
  if (typing(e.target) || e.altKey) return;

  const handled = (() => {
    switch (e.key) {
      case " ":
        if (ctrl) return false;
        call(PlayerService.TogglePause());
        return true;
      case "ArrowLeft":
        call(ctrl ? PlayerService.Prev() : PlayerService.SeekBy(inBook() ? -15 : -5));
        return true;
      case "ArrowRight":
        call(ctrl ? PlayerService.Next() : PlayerService.SeekBy(inBook() ? 30 : 5));
        return true;
      case "ArrowUp":
      case "ArrowDown": {
        if (!ctrl) return false;
        const v = Math.max(0, Math.min(100, player.now.volume + (e.key === "ArrowUp" ? 5 : -5)));
        player.now.volume = v;
        call(PlayerService.SetVolume(v));
        return true;
      }
      case "m":
      case "M":
        if (ctrl && e.shiftKey) {
          call(UIService.EnterMini());
          return true;
        }
        if (ctrl || e.shiftKey) return false;
        call(PlayerService.SetMuted(!player.now.muted));
        return true;
      case "?":
      case "F1":
        help.open = true;
        return true;
    }
    return false;
  })();
  if (handled) e.preventDefault();
}
