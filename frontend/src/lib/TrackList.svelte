<script lang="ts" generics="T extends { path: string; title: string; artist: string; album: string; duration: number; trackNo?: number }">
  import Icon from "./Icon.svelte";
  import VirtualList from "./VirtualList.svelte";
  import { fmtTime, isPlaying, player } from "./player.svelte";

  let {
    tracks,
    onplay,
    onenqueue,
    onremove,
    current = -1,
    numbers = "index",
    showAlbum = true,
  }: {
    tracks: T[];
    onplay: (i: number) => void;
    onenqueue?: (i: number) => void;
    onremove?: (i: number) => void;
    /** Index to highlight; -1 highlights rows whose path is playing. */
    current?: number;
    /** First column: row number, or the tag's track number. */
    numbers?: "index" | "track";
    showAlbum?: boolean;
  } = $props();

  const playingPath = $derived(player.now.track?.path ?? "");
  const isCurrent = (t: T, i: number) => (current >= 0 ? i === current : t.path === playingPath);
</script>

<div class="list" class:noalbum={!showAlbum}>
  <VirtualList items={tracks}>
    {#snippet header()}
      <div class="row head">
        <span class="n">#</span><span>Title</span><span>Artist</span>
        {#if showAlbum}<span>Album</span>{/if}
        <span class="d">Time</span><span></span>
      </div>
    {/snippet}
    {#snippet row(t, i)}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="row" class:current={isCurrent(t, i)} ondblclick={() => onplay(i)}>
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
    grid-template-columns: 44px minmax(0, 3fr) minmax(0, 2fr) minmax(0, 2fr) 56px 40px;
    align-items: center;
    gap: 10px;
    height: 30px;
    padding: 0 12px;
    box-sizing: border-box;
  }
  .noalbum .row {
    grid-template-columns: 44px minmax(0, 3fr) minmax(0, 2fr) 56px 40px;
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
