<script lang="ts" generics="T extends { path: string; title: string; artist: string; album: string; duration: number; trackNo?: number }">
  import Icon from "./Icon.svelte";
  import VirtualList from "./VirtualList.svelte";
  import { fmtTime, isPlaying, player } from "./player.svelte";
  import { startTrackDrag, toQueueTrack } from "./dragTracks.svelte";

  let {
    tracks,
    onplay,
    onenqueue,
    onremove,
    onaddto,
    onmove,
    current = -1,
    numbers = "index",
    showAlbum = true,
  }: {
    tracks: T[];
    onplay: (i: number) => void;
    onenqueue?: (i: number) => void;
    onremove?: (i: number) => void;
    /** "Add to playlist" button; gets the button so a menu can open next to it. */
    onaddto?: (i: number, anchor: Element) => void;
    /** Enables drag-to-reorder: move item from to index to. */
    onmove?: (from: number, to: number) => void;
    /** Index to highlight; -1 highlights rows whose path is playing. */
    current?: number;
    /** First column: row number, or the tag's track number. */
    numbers?: "index" | "track";
    showAlbum?: boolean;
  } = $props();

  const playingPath = $derived(player.now.track?.path ?? "");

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

<div class="list" class:noalbum={!showAlbum} class:reorder={!!onmove} class:dragging={dragFrom >= 0}>
  <VirtualList items={tracks} bind:this={vlist}>
    {#snippet header()}
      <div class="row head">
        {#if onmove}<span></span>{/if}
        <span class="n">#</span><span>Title</span><span>Artist</span>
        {#if showAlbum}<span>Album</span>{/if}
        <span class="d">Time</span><span></span>
      </div>
    {/snippet}
    {#snippet row(t, i)}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div
        class="row"
        class:current={isCurrent(t, i)}
        class:drag-src={i === dragFrom}
        class:drop-before={dragFrom >= 0 && dropAt === i}
        class:drop-after={dragFrom >= 0 && dropAt === tracks.length && i === tracks.length - 1}
        ondblclick={() => onplay(i)}
        onpointerdown={(e) => startTrackDrag(e, () => [toQueueTrack(t)], t.artist ? `${t.title} — ${t.artist}` : t.title)}
      >
        {#if onmove}
          <span
            class="handle"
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
        <span class="d">{t.duration ? fmtTime(t.duration) : ""}</span>
        <span class="act">
          {#if onaddto}
            <button class="icon-btn" title="Add to playlist" onclick={(e) => onaddto(i, e.currentTarget)}>
              <Icon name="playlistAdd" size={15} />
            </button>
          {/if}
          {#if onenqueue}
            <button class="icon-btn" title="Add to queue" onclick={() => onenqueue(i)}>
              <Icon name="queueAdd" size={15} />
            </button>
          {/if}
          {#if onremove}
            <button class="icon-btn" title="Remove from queue" onclick={() => onremove(i)}>
              <Icon name="close" size={14} />
            </button>
          {/if}
        </span>
      </div>
    {/snippet}
  </VirtualList>
</div>

<style>
  .list {
    height: 100%;
    font-size: 13px;
  }
  .row {
    display: grid;
    grid-template-columns: 44px minmax(0, 3fr) minmax(0, 2fr) minmax(0, 2fr) 56px 64px;
    align-items: center;
    gap: 10px;
    height: 30px;
    padding: 0 12px;
    box-sizing: border-box;
  }
  .noalbum .row {
    grid-template-columns: 44px minmax(0, 3fr) minmax(0, 2fr) 56px 64px;
  }
  .reorder .row {
    grid-template-columns: 16px 36px minmax(0, 3fr) minmax(0, 2fr) minmax(0, 2fr) 56px 64px;
    padding-left: 4px;
  }
  .reorder.noalbum .row {
    grid-template-columns: 16px 36px minmax(0, 3fr) minmax(0, 2fr) 56px 64px;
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
</style>
