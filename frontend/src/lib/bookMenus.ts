// The speed and sleep-timer menus, shared by the now-playing bar and the book view.
import { BookService, PlayerService, UIService } from "../../bindings/katmusic/services";
import type { Book } from "../../bindings/katmusic/internal/library/models";
import { openMenu, type MenuItem } from "./contextMenu.svelte";
import { call, fmtTime, player } from "./player.svelte";
import { fmtSpeed, speeds } from "./bookmath";
import { askBookNames } from "./playlists.svelte";

/** Lets the user correct a book's title and author. */
export async function editBookNames(b: Book) {
  const r = await askBookNames("Edit title and author", b.title, b.author, b.edited);
  if (r === null) return;
  if (r === "auto") call(BookService.SetNames(b.id, "", ""));
  else call(BookService.SetNames(b.id, r.name, r.author));
}

/** Opens the speed menu below the clicked element, for book id. */
export function speedMenu(e: MouseEvent, id: number, current: number) {
  const items: MenuItem[] = speeds.map((s) => ({
    label: fmtSpeed(s) + (s === 1 ? " (normal)" : ""),
    icon: Math.abs(s - current) < 0.001 ? "check" : undefined,
    action: () => call(BookService.SetSpeed(id, s)),
  }));
  openAt(e, items, "Playback speed");
}

export function sleepMenu(e: MouseEvent) {
  const s = player.sleep;
  const items: MenuItem[] = [
    ...[5, 10, 15, 30, 45, 60, 90].map((m) => ({ label: `${m} minutes`, action: () => call(PlayerService.SetSleepTimer(m)) })),
    {
      label: player.now.context ? "End of chapter" : "End of track",
      icon: s.active && s.atEnd ? "check" : undefined,
      action: () => call(PlayerService.SleepAtEnd()),
    },
    ...(s.active ? (["separator", { label: "Turn off", icon: "close", action: () => call(PlayerService.CancelSleep()) }] as MenuItem[]) : []),
  ];
  openAt(e, items, s.active ? `Sleep in ${fmtTime(s.remaining)}` : "Sleep timer");
}

/** Opens a menu just above (or below) the button rather than at the cursor. */
export function openAt(e: MouseEvent, items: MenuItem[], title: string) {
  const r = (e.currentTarget as Element).getBoundingClientRect();
  // in the lower half the menu flips up: anchor it to the button's top then
  const y = r.bottom > window.innerHeight / 2 ? r.top : r.bottom;
  const fake = { clientX: r.left, clientY: y, preventDefault: () => e.preventDefault() } as MouseEvent;
  openMenu(fake, items, title);
}

/** The right-click menu of a book. */
export function bookMenu(e: MouseEvent, b: Book, open?: () => void) {
  const started = b.progress.started && !b.progress.finished;
  openMenu(
    e,
    [
      { label: started ? "Resume" : "Play", icon: "play", action: () => call(BookService.Play(b.id)) },
      ...(started ? [{ label: "Play from the beginning", icon: "restart", action: () => call(BookService.PlayFromStart(b.id)) }] : []),
      "separator",
      ...(open ? [{ label: "Open book", icon: "book", action: open }] : []),
      b.progress.finished
        ? { label: "Mark as not finished", icon: "close", action: () => call(BookService.MarkFinished(b.id, false)) }
        : { label: "Mark as finished", icon: "check", action: () => call(BookService.MarkFinished(b.id, true)) },
      { label: "Edit title and author…", icon: "edit", action: () => editBookNames(b) },
      { label: "Show in folder", icon: "folder", action: () => call(UIService.ShowInFolder(b.coverPath)) },
    ],
    b.title,
  );
}
