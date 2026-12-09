// Column sorting for track tables. Views sort their own array, so row
// indices passed to actions still point into what's displayed.

export type SortKey = "title" | "artist" | "album" | "duration";
export type Sort = { key: SortKey; desc: boolean } | null;

type Sortable = { title: string; artist: string; album: string; duration: number; trackNo?: number; discNo?: number };

const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });

/** Text order with empty values last, whatever the direction. */
function text(a: string, b: string): number {
  if (!a !== !b) return a ? -1 : 1;
  return collator.compare(a, b);
}

// Ties fall through to the next comparator: artist → album → disc/track → title.
const byAlbumOrder = (a: Sortable, b: Sortable) =>
  (a.discNo ?? 0) - (b.discNo ?? 0) || (a.trackNo ?? 0) - (b.trackNo ?? 0) || text(a.title, b.title);

const comparators: Record<SortKey, (a: Sortable, b: Sortable) => number> = {
  title: (a, b) => text(a.title, b.title) || text(a.artist, b.artist),
  artist: (a, b) => text(a.artist, b.artist) || text(a.album, b.album) || byAlbumOrder(a, b),
  album: (a, b) => text(a.album, b.album) || byAlbumOrder(a, b),
  duration: (a, b) => a.duration - b.duration || text(a.title, b.title),
};

/** Returns tracks sorted by sort (a new array), or tracks itself when sort is null. */
export function sortTracks<T extends Sortable>(tracks: T[], sort: Sort): T[] {
  if (!sort) return tracks;
  const { key, desc } = sort;
  const cmp = comparators[key];
  const empty = (t: Sortable) => (key === "duration" ? !t.duration : !t[key]);
  // decorate with the index so equal rows keep library order
  return tracks
    .map((t, i) => ({ t, i }))
    .sort((x, y) => {
      const ex = empty(x.t), ey = empty(y.t);
      if (ex !== ey) return ex ? 1 : -1; // blanks last in both directions
      const c = cmp(x.t, y.t);
      return (desc ? -c : c) || x.i - y.i;
    })
    .map((x) => x.t);
}

/** Header click: ascending, then descending, then back to library order. */
export function nextSort(sort: Sort, key: SortKey): Sort {
  if (sort?.key !== key) return { key, desc: false };
  return sort.desc ? null : { key, desc: true };
}
