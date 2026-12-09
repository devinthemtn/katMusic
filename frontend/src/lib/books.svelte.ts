// Audiobook state shared by the views and the now-playing bar.
import { Events } from "@wailsio/runtime";
import { BookService } from "../../bindings/katmusic/services";
import type { BookDetail, Progress } from "../../bindings/katmusic/internal/library/models";
import { BooksChanged, BooksProgress, BooksScan, PlayerStatus } from "../../bindings/events";
import { player } from "./player.svelte";
import { bookOffset, chapterAt, chapterLength } from "./bookmath";

export const bk = $state({
  /** Bumped whenever books change; views re-query when it does. */
  version: 0,
  folders: [] as string[],
  scan: { running: false, folder: "", found: 0, done: 0, total: 0, removed: 0 } as Progress,
  /** The book that is the player's context, with its chapters (null for music). */
  playing: null as BookDetail | null,
  /** Saved offsets (seconds into the book) by book id, from books:progress. */
  offsets: {} as Record<number, number>,
});

let started = false;

/** Subscribe to book events. Safe to call twice. */
export function startBookSync() {
  if (started) return;
  started = true;
  Events.On(BooksChanged, () => {
    bk.version++;
    refreshFolders();
    loadPlaying(player.now.context, true);
  });
  Events.On(BooksScan, (ev) => {
    bk.scan = ev.data;
  });
  Events.On(BooksProgress, (ev) => {
    bk.offsets[ev.data.id] = ev.data.offset;
  });
  Events.On(PlayerStatus, (ev) => loadPlaying(ev.data.context));
  BookService.ScanStatus().then((p) => {
    bk.scan = p;
  });
  refreshFolders();
  loadPlaying(player.now.context);
}

async function refreshFolders() {
  bk.folders = (await BookService.Folders()) ?? [];
}

let loadedCtx = "";
async function loadPlaying(ctx: string | undefined, force = false) {
  ctx ??= "";
  if (ctx === loadedCtx && !force) return;
  loadedCtx = ctx;
  const id = bookIdOf(ctx);
  if (!id) {
    bk.playing = null;
    return;
  }
  try {
    const d = await BookService.Book(id);
    if (loadedCtx === ctx) bk.playing = d;
  } catch {
    if (loadedCtx === ctx) bk.playing = null;
  }
}

export function bookIdOf(ctx: string | undefined): number {
  const m = /^book:(\d+)$/.exec(ctx ?? "");
  return m ? Number(m[1]) : 0;
}

/** The playing book's position: file durations (player's when known), chapter and offsets. */
export function playingPosition() {
  const b = bk.playing;
  if (!b || bookIdOf(player.now.context) !== b.id) return null;
  const filePos = Math.max(0, player.queue.current);
  const durations = (b.fileList ?? []).map((f, i) => (i === filePos && player.duration > 0 ? player.duration : f.duration));
  const chapters = b.chapterList ?? [];
  const ci = chapterAt(chapters, filePos, player.pos);
  const chapter = chapters[ci];
  const chLen = ci >= 0 ? chapterLength(chapters, ci, durations) : player.duration;
  const chStart = chapter && chapter.filePos === filePos ? chapter.start : 0;
  const offset = bookOffset(durations, filePos, player.pos);
  const total = durations.reduce((a, d) => a + d, 0) || b.duration;
  return { book: b, filePos, durations, chapterIndex: ci, chapter, chStart, chLen, offset, total };
}

/** Seconds into book b: live while it plays, else the last saved place. */
export function offsetOf(b: { id: number; progress: { offset: number } }): number {
  // check the id first: only the playing book's card should follow the
  // position (4×/s), not every card on the page
  if (bookIdOf(player.now.context) === b.id) {
    const pp = playingPosition();
    if (pp && pp.book.id === b.id) return pp.offset;
  }
  return bk.offsets[b.id] ?? b.progress.offset;
}
