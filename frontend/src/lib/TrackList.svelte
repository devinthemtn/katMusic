<script lang="ts" generics="T extends { path: string; title: string; artist: string; album: string; duration: number; trackNo?: number; albumArtist?: string }">
  import Icon from "./Icon.svelte";
  import VirtualList from "./VirtualList.svelte";
  import { fmtTime, isPlaying, player } from "./player.svelte";
  import { startTrackDrag, toQueueTrack } from "./dragTracks.svelte";
  import { SvelteSet } from "svelte/reactivity";
  import { untrack } from "svelte";
  import { nextSort, type Sort, type SortKey } from "./sortTracks";
  import { openMenu, type MenuItem } from "./contextMenu.svelte";
  import { go } from "./library.svelte";
  import { call } from "./player.svelte";
  import { PlayerService, UIService } from "../../bindings/katmusic/services";
  import { canFav, isFav, setFav, toggleFav } from "./favorites.svelte";
  import { fmtGain, gainMenu, gainOf } from "./gain.svelte";

  let {
    tracks,
    onplay,
    onplaymany,
    onenqueue,
    onremove,
    onaddto,
    onmove,
    removeLabel = "Remove",
    current = -1,
    numbers = "index",
    showAlbum = true,
    sort,
    onsort,
    inQueue = false,
  }: {
    tracks: T[];
    /** Play starting at row i (double-click, play button). */
    onplay: (i: number) => void;
    /** Play just these rows (selection bar, Enter). Defaults to onplay(first). */
    onplaymany?: (rows: number[]) => void;
    /** Row actions get the clicked row, or the whole selection if the row is part of it. */
    onenqueue?: (rows: number[]) => void;
    onremove?: (rows: number[]) => void;
    /** "Add to playlist"; gets the button so a menu can open next to it. */
    onaddto?: (rows: number[], anchor: Element | { x: number; y: number }) => void;
    removeLabel?: string;
    /** Enables drag-to-reorder: move item from to index to. */
    onmove?: (from: number, to: number) => void;
    /** Index to highlight; -1 highlights rows whose path is playing. */
    current?: number;
    /** First column: row number, or the tag's track number. */
    numbers?: "index" | "track";
    showAlbum?: boolean;
    /** Current column sort; headers are clickable when onsort is given. */
    sort?: Sort;
    onsort?: (sort: Sort) => void;
    /** The list is the play queue itself: no "Play next". */
    inQueue?: boolean;
  } = $props();

  const playingPath = $derived(player.now.track?.path ?? "");

  // ---- selection ----
  let listEl = $state<HTMLDivElement>();
  const selected = new SvelteSet<number>();
  let anchor = -1; // where a shift-click range starts

  // A changed track list (re-query, removal, reorder) starts with no
  // selection. Compare contents, not identity: the queue is re-sent on every
  // track change and that shouldn't drop the selection.
  let lastKey = "";
  $effect(() => {
    const key = tracks.length + "\n" + tracks.map((t) => t.path).join("\n");
    if (key === lastKey) return;
    lastKey = key;
    untrack(() => {
      selected.clear();
      anchor = -1;
    });
  });

  const sortedSelection = () => [...selected].sort((a, b) => a - b);

  /** The rows an action on row i applies to. */
  function rowsFor(i: number): number[] {
    return selected.has(i) && selected.size > 1 ? sortedSelection() : [i];
  }

  function rowClick(e: MouseEvent, i: number) {
    if ((e.target as Element).closest("button, .handle")) return;
    const toggle = e.ctrlKey || e.metaKey;
    if (e.shiftKey && anchor >= 0) {
      if (!toggle) selected.clear();
      const [a, b] = anchor < i ? [anchor, i] : [i, anchor];
      for (let k = a; k <= b; k++) selected.add(k);
    } else if (toggle) {
      if (selected.has(i)) selected.delete(i);
      else selected.add(i);
      anchor = i;
    } else {
      selected.clear();
      selected.add(i);
      anchor = i;
    }
  }

  function playRows(rows: number[]) {
    if (!rows.length) return;
    if (onplaymany) onplaymany(rows);
    else onplay(rows[0]);
  }

  function keydown(e: KeyboardEvent) {
    if ((e.target as Element).closest("input")) return;
    const mod = e.ctrlKey || e.metaKey;
    if (mod && e.key.toLowerCase() === "a") {
      e.preventDefault();
      for (let k = 0; k < tracks.length; k++) selected.add(k);
    } else if (e.key === "Escape") {
      selected.clear();
    } else if ((e.key === "Delete" || e.key === "Backspace") && onremove && selected.size) {
      e.preventDefault();
      onremove(sortedSelection());
    } else if (e.key === "Enter" && selected.size) {
      playRows(sortedSelection());
    }
  }

  function dragLabel(i: number) {
    const rows = rowsFor(i);
    if (rows.length > 1) return `${rows.length} tracks`;
    const t = tracks[i];
    return t.artist ? `${t.title} — ${t.artist}` : t.title;
  }

  // ---- right-click menu ----
  function contextMenu(e: MouseEvent, i: number) {
    // like a file manager: right-clicking outside the selection selects that row
    if (!selected.has(i)) {
      selected.clear();
      selected.add(i);
      anchor = i;
    }
    const rows = rowsFor(i);
    const one = rows.length === 1 ? tracks[i] : null;
    const queueTracks = () => rows.map((k) => toQueueTrack(tracks[k]));
    const items: MenuItem[] = [
      { label: rows.length > 1 ? `Play ${rows.length} tracks` : "Play", icon: "play", action: () => (one ? onplay(i) : playRows(rows)) },
    ];
    if (!inQueue) items.push({ label: "Play next", icon: "playNext", action: () => call(PlayerService.PlayNext(queueTracks())) });
    if (onenqueue) items.push({ label: "Add to queue", icon: "queueAdd", action: () => onenqueue(rows) });
    if (onaddto) items.push({ label: "Add to playlist…", icon: "playlistAdd", action: () => onaddto(rows, { x: e.clientX, y: e.clientY }) });
    const paths = rows.map((k) => tracks[k].path);
    const allFav = paths.every(isFav);
    if (allFav || paths.some(canFav))
      items.push({
        label: allFav ? "Remove from favorites" : "Add to favorites",
        icon: allFav ? "starOutline" : "star",
        action: () => setFav(paths, !allFav),
      });
    const g = one ? gainOf(one.path) : 0;
    items.push({
      label: g ? `Volume adjustment (${fmtGain(g)})…` : "Volume adjustment…",
      icon: "volume",
      // a second menu where this one was: the first closes when an item is picked
      action: () => setTimeout(() => gainMenu(e.clientX, e.clientY, paths)),
    });
    if (one) {
      items.push("separator");
      if (one.artist) items.push({ label: `Go to ${one.artist}`, icon: "artist", action: () => go({ kind: "artist", name: one.albumArtist || one.artist }) });
      if (one.album)
        items.push({ label: `Go to ${one.album}`, icon: "album", action: () => go({ kind: "album", artist: one.albumArtist || one.artist, title: one.album }) });
      items.push({ label: "Show in folder", icon: "folder", action: () => call(UIService.ShowInFolder(one.path)) });
    }
    if (onremove) {
      items.push("separator");
      items.push({ label: rows.length > 1 ? `${removeLabel} (${rows.length})` : removeLabel, icon: "trash", danger: true, action: () => onremove(rows) });
    }
    openMenu(e, items, one ? "" : `${rows.length} tracks`);
  }

  // ---- drag to reorder ----
  let vlist = $state<VirtualList<T>>();
  let dragFrom = $state(-1);
  let dropAt = $state(-1); // insertion index, 0..tracks.length
  let autoScroll = 0;

  function dragStart(e: PointerEvent, i: number) {
    if (!onmove || e.button !== 0) return;
    e.preventDefault();
    dragFrom = i;
    dropAt = i;
    // listen on window: the row can unmount while the list scrolls
    window.addEventListener("pointermove", dragMove);
    window.addEventListener("pointerup", dragEnd, { once: true });
    window.addEventListener("pointercancel", dragEnd, { once: true });
  }
  function dragMove(e: PointerEvent) {
    if (dragFrom < 0 || !vlist) return;
    dropAt = vlist.indexAt(e.clientY);
    // scroll when near the top or bottom edge
    const r = vlist.rect();
    const edge = 40;
    const dy = e.clientY < r.top + edge ? -12 : e.clientY > r.bottom - edge ? 12 : 0;
    clearInterval(autoScroll);
    if (dy) autoScroll = setInterval(() => vlist?.scrollBy(dy), 30);
  }
  function dragEnd() {
    window.removeEventListener("pointermove", dragMove);
    window.removeEventListener("pointerup", dragEnd);
    window.removeEventListener("pointercancel", dragEnd);
    clearInterval(autoScroll);
    if (dragFrom < 0) return;
    const from = dragFrom;
    // dropping below itself shifts the target up by one
    const to = dropAt > from ? dropAt - 1 : dropAt;
    dragFrom = dropAt = -1;
    if (to !== from) onmove?.(from, to);
  }
  const isCurrent = (t: T, i: number) => (current >= 0 ? i === current : t.path === playingPath);
</script>

{#snippet col(key: SortKey, label: string, cls = "")}
  {#if onsort}
    <button
      class="sort {cls}"
      class:on={sort?.key === key}
      title={sort?.key === key ? (sort.desc ? "Back to library order" : "Sort descending") : `Sort by ${label.toLowerCase()}`}
      onclick={() => onsort(nextSort(sort ?? null, key))}
    >
      {label}{#if sort?.key === key}<Icon name={sort.desc ? "arrowDown" : "arrowUp"} size={12} />{/if}
    </button>
  {:else}
    <span class={cls}>{label}</span>
  {/if}
{/snippet}

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div
  class="list"
  class:noalbum={!showAlbum}
  class:reorder={!!onmove}
  class:dragging={dragFrom >= 0}
  bind:this={listEl}
  tabindex="0"
  role="listbox"
  aria-multiselectable="true"
  onkeydown={keydown}
>
  <VirtualList items={tracks} bind:this={vlist}>
    {#snippet header()}
      <div class="row head">
        {#if onmove}<span></span>{/if}
        <span class="n">#</span>
        {@render col("title", "Title")}
        {@render col("artist", "Artist")}
        {#if showAlbum}{@render col("album", "Album")}{/if}
        <span></span>
        {@render col("duration", "Time", "d")}
        <span></span>
      </div>
    {/snippet}
    {#snippet row(t, i)}
      <!-- keys (Ctrl+A, Esc, Delete, Enter) are handled once on the listbox, not per row -->
      <!-- svelte-ignore a11y_interactive_supports_focus, a11y_click_events_have_key_events -->
      <div
        class="row"
        class:current={isCurrent(t, i)}
        class:selected={selected.has(i)}
        role="option"
        aria-selected={selected.has(i)}
        onclick={(e) => rowClick(e, i)}
        class:drag-src={i === dragFrom}
        class:drop-before={dragFrom >= 0 && dropAt === i}
        class:drop-after={dragFrom >= 0 && dropAt === tracks.length && i === tracks.length - 1}
        ondblclick={() => onplay(i)}
        oncontextmenu={(e) => contextMenu(e, i)}
        onpointerdown={(e) => {
          listEl?.focus({ preventScroll: true });
          startTrackDrag(e, () => rowsFor(i).map((k) => toQueueTrack(tracks[k])), dragLabel(i));
        }}
      >
        {#if onmove}
          <span
            class="handle"
            role="button"
            tabindex="-1"
            aria-label="Drag to reorder"
            title="Drag to reorder"
            onpointerdown={(e) => dragStart(e, i)}><Icon name="drag" size={14} /></span
          >
        {/if}
        <span class="n">
          {#if isCurrent(t, i)}
            <Icon name={isPlaying() ? "volume" : "pause"} size={14} />
          {:else}
            <button class="num-play" title="Play" onclick={() => onplay(i)}>
              <span class="num">{numbers === "track" && t.trackNo ? t.trackNo : i + 1}</span>
              <span class="play"><Icon name="play" size={14} /></span>
            </button>
          {/if}
        </span>
        <span class="title" title={t.title}>{t.title}</span>
        <span title={t.artist}>{t.artist}</span>
        {#if showAlbum}<span title={t.album}>{t.album}</span>{/if}
        <span class="fav">
          {#if isFav(t.path) || canFav(t.path)}<button
            class="star"
            class:on={isFav(t.path)}
            title={isFav(t.path) ? "Remove from favorites" : "Add to favorites"}
            onclick={() => toggleFav(t.path)}
          >
            <Icon name={isFav(t.path) ? "star" : "starOutline"} size={15} />
          </button>{/if}
        </span>
        <span class="d">{t.duration ? fmtTime(t.duration) : ""}</span>
        <span class="act">
          {#if onaddto}
            <button class="icon-btn" title="Add to playlist" onclick={(e) => onaddto(rowsFor(i), e.currentTarget)}>
              <Icon name="playlistAdd" size={15} />
            </button>
          {/if}
          {#if onenqueue}
            <button class="icon-btn" title="Add to queue" onclick={() => onenqueue(rowsFor(i))}>
              <Icon name="queueAdd" size={15} />
            </button>
          {/if}
          {#if onremove}
            <button class="icon-btn" title={removeLabel} onclick={() => onremove(rowsFor(i))}>
              <Icon name="close" size={14} />
            </button>
          {/if}
        </span>
      </div>
    {/snippet}
  </VirtualList>

  {#if selected.size > 1}
    <div class="selbar">
      <span class="count">{selected.size} selected</span>
      <button class="btn" onclick={() => playRows(sortedSelection())}><Icon name="play" size={15} /> Play</button>
      {#if onenqueue}
        <button class="icon-btn" title="Add to queue" onclick={() => onenqueue(sortedSelection())}><Icon name="queueAdd" size={17} /></button>
      {/if}
      {#if onaddto}
        <button class="icon-btn" title="Add to playlist" onclick={(e) => onaddto(sortedSelection(), e.currentTarget)}>
          <Icon name="playlistAdd" size={17} />
        </button>
      {/if}
      {#if onremove}
        <button class="icon-btn" title={removeLabel} onclick={() => onremove(sortedSelection())}><Icon name="trash" size={17} /></button>
      {/if}
      <button class="icon-btn" title="Clear selection (Esc)" onclick={() => selected.clear()}><Icon name="close" size={16} /></button>
    </div>
  {/if}
</div>

<style>
  .list {
    height: 100%;
    font-size: 13px;
    position: relative;
    outline: none;
  }
  .row.selected,
  .row.selected:hover {
    background: color-mix(in srgb, var(--accent) 22%, transparent);
  }
  .selbar {
    position: absolute;
    left: 50%;
    bottom: 12px;
    transform: translateX(-50%);
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 6px 8px 6px 14px;
    background: var(--bg-raised);
    border: 1px solid var(--accent);
    border-radius: 10px;
    box-shadow: 0 8px 28px var(--shadow);
    z-index: 2;
    white-space: nowrap;
  }
  .selbar .count {
    font-weight: 600;
    margin-right: 6px;
  }
  .row {
    display: grid;
    grid-template-columns: 44px minmax(0, 3fr) minmax(0, 2fr) minmax(0, 2fr) 22px 56px 64px;
    align-items: center;
    gap: 10px;
    height: 30px;
    padding: 0 12px;
    box-sizing: border-box;
  }
  .noalbum .row {
    grid-template-columns: 44px minmax(0, 3fr) minmax(0, 2fr) 22px 56px 64px;
  }
  .reorder .row {
    grid-template-columns: 16px 36px minmax(0, 3fr) minmax(0, 2fr) minmax(0, 2fr) 22px 56px 64px;
    padding-left: 4px;
  }
  .reorder.noalbum .row {
    grid-template-columns: 16px 36px minmax(0, 3fr) minmax(0, 2fr) 22px 56px 64px;
  }
  .handle {
    cursor: grab;
    color: var(--muted);
    visibility: hidden;
    display: flex;
    touch-action: none;
  }
  .row:hover .handle,
  .drag-src .handle {
    visibility: visible;
  }
  .dragging,
  .dragging .handle {
    cursor: grabbing;
    user-select: none;
  }
  .drag-src {
    opacity: 0.45;
  }
  .drop-before {
    box-shadow: inset 0 2px 0 var(--accent);
  }
  .drop-after {
    box-shadow: inset 0 -2px 0 var(--accent);
  }
  .row:not(.head) {
    user-select: none;
  }
  .row > span {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .sort {
    display: flex;
    align-items: center;
    gap: 3px;
    min-width: 0;
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    color: inherit;
    cursor: pointer;
    text-align: left;
    white-space: nowrap;
    overflow: hidden;
  }
  .sort:hover,
  .sort.on {
    color: var(--text);
  }
  .sort.d {
    justify-content: flex-end;
  }
  .head {
    background: var(--bg);
    color: var(--muted);
    font-size: 12px;
    border-bottom: 1px solid var(--border);
  }
  .row:not(.head):hover {
    background: var(--hover);
  }
  .current {
    color: var(--accent);
  }
  .n {
    text-align: right;
    color: var(--muted);
    display: flex;
    justify-content: flex-end;
  }
  .current .n {
    color: var(--accent);
  }
  .num-play {
    border: 0;
    background: none;
    padding: 0;
    color: inherit;
    cursor: pointer;
    font-variant-numeric: tabular-nums;
  }
  .num-play .play {
    display: none;
    color: var(--text);
  }
  .row:hover .num-play .num {
    display: none;
  }
  .row:hover .num-play .play {
    display: inline;
  }
  .d {
    text-align: right;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .act {
    display: flex;
    justify-content: flex-end;
    visibility: hidden;
  }
  .act .icon-btn {
    padding: 3px;
  }
  .row:hover .act {
    visibility: visible;
  }
  .fav {
    display: flex;
    justify-content: center;
  }
  .star {
    display: flex;
    border: 0;
    background: none;
    padding: 2px;
    color: var(--muted);
    cursor: pointer;
    visibility: hidden;
  }
  .star:hover {
    color: var(--text);
  }
  .star.on {
    color: var(--accent);
    visibility: visible;
  }
  .row:hover .star {
    visibility: visible;
  }
</style>
