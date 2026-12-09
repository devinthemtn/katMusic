// Positions in an audiobook: (file, seconds into it) ⇄ seconds into the book,
// chapter lookup, and how lengths are written. Mirrors internal/library/bookmath.go.

export interface ChapterLike {
  title: string;
  filePos: number;
  start: number;
  length: number;
  offset: number;
}

/** Seconds from the start of the book to pos seconds into file filePos. */
export function bookOffset(durations: number[], filePos: number, pos: number): number {
  let off = 0;
  for (let i = 0; i < filePos && i < durations.length; i++) off += durations[i];
  return off + Math.max(pos, 0);
}

/** The chapter playing at pos seconds into file filePos, or -1 if there are none. */
export function chapterAt(chapters: ChapterLike[], filePos: number, pos: number): number {
  let at = -1;
  for (let i = 0; i < chapters.length; i++) {
    const c = chapters[i];
    // a little before a chapter's start counts as in it (seeks can land early)
    if (c.filePos < filePos || (c.filePos === filePos && c.start <= pos + 0.25)) at = i;
    else break;
  }
  return at < 0 && chapters.length ? 0 : at;
}

/** A chapter's length, falling back to the rest of its file when unknown. */
export function chapterLength(chapters: ChapterLike[], i: number, durations: number[]): number {
  const c = chapters[i];
  if (!c) return 0;
  const next = chapters[i + 1];
  if (next && next.filePos === c.filePos) return Math.max(next.start - c.start, 0);
  if (c.length > 0 && (!next || next.filePos !== c.filePos)) return Math.max(Math.min(c.length, (durations[c.filePos] || Infinity) - c.start), 0);
  return Math.max((durations[c.filePos] ?? 0) - c.start, 0);
}

/** "10 h 5 m", "42 m", "under a minute". */
export function fmtLength(s: number): string {
  if (!isFinite(s) || s < 60) return s > 0 ? "under a minute" : "0 m";
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  return h ? `${h} h ${m} m` : `${m} m`;
}

/** Fraction of the book done, 0–1. */
export function fraction(offset: number, duration: number): number {
  return duration > 0 ? Math.min(1, Math.max(0, offset / duration)) : 0;
}

/** "1.25×", "2×". */
export function fmtSpeed(v: number): string {
  return `${Number((v || 1).toFixed(2))}×`;
}

export const speeds = [0.75, 1, 1.1, 1.25, 1.5, 1.75, 2, 2.5];

export type BookSort = "title" | "author" | "recent" | "added";

export const bookSorts: { value: BookSort; label: string }[] = [
  { value: "title", label: "Title" },
  { value: "author", label: "Author" },
  { value: "recent", label: "Recently played" },
  { value: "added", label: "Recently added" },
];

interface SortableBook {
  title: string;
  author: string;
  addedAt: number;
  progress: { updatedAt: number };
}

const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });

/** A sorted copy of books. Books without an author, or never played, go last. */
export function sortBooks<T extends SortableBook>(books: T[], by: BookSort): T[] {
  const byTitle = (a: T, b: T) => collator.compare(a.title, b.title);
  const cmp: Record<BookSort, (a: T, b: T) => number> = {
    title: byTitle,
    author: (a, b) => {
      if (!a.author !== !b.author) return a.author ? -1 : 1;
      return collator.compare(a.author, b.author) || byTitle(a, b);
    },
    recent: (a, b) => b.progress.updatedAt - a.progress.updatedAt || byTitle(a, b),
    added: (a, b) => b.addedAt - a.addedAt || byTitle(a, b),
  };
  return [...books].sort(cmp[by] ?? byTitle);
}
