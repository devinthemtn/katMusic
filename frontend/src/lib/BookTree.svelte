<script lang="ts">
  // The Audiobooks view's Authors list: authors, which open into their
  // series and other books; series open into their books, in reading order.
  import type { AuthorShelf, Book } from "../../bindings/katmusic/internal/library/models";
  import { BookService } from "../../bindings/katmusic/services";
  import Icon from "./Icon.svelte";
  import { go } from "./library.svelte";
  import { artURL, call, isPlaying, player } from "./player.svelte";
  import { bookIdOf, offsetOf } from "./books.svelte";
  import { fmtLength, fraction } from "./bookmath";
  import { bookMenu } from "./bookMenus";

  let { shelves, expandAll = false }: { shelves: AuthorShelf[]; expandAll?: boolean } = $props();

  // what's open, remembered between runs: "a:<author>" and "s:<author>/<series>"
  const openKey = "katmusic.bookTreeOpen";
  let opened = $state<Set<string>>(new Set(JSON.parse(localStorage.getItem(openKey) || "[]")));

  const isOpen = (k: string) => expandAll || opened.has(k);
  function toggle(k: string) {
    const next = new Set(opened);
    if (next.has(k)) next.delete(k);
    else next.add(k);
    opened = next;
    localStorage.setItem(openKey, JSON.stringify([...next]));
  }
  const authorKey = (a: AuthorShelf) => `a:${a.name}`;
  const seriesKey = (a: AuthorShelf, s: string) => `s:${a.name}/${s}`;

  const open = (b: Book) => go({ kind: "book", id: b.id });
  function note(b: Book) {
    const offset = offsetOf(b);
    if (b.progress.finished) return "Finished";
    if (offset > 0) return `${fmtLength(Math.max(0, b.duration - offset) / (b.progress.speed || 1))} left`;
    return fmtLength(b.duration);
  }
  const plural = (n: number, one: string) => `${n} ${one}${n === 1 ? "" : "s"}`;
  let failed = $state<Record<number, boolean>>({});
</script>

{#snippet bookRow(b: Book, indent: number)}
  {@const current = bookIdOf(player.now.context) === b.id}
  {@const pct = fraction(offsetOf(b), b.duration) * 100}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div
    class="row book"
    style:--indent={indent}
    role="button"
    tabindex="0"
    onclick={() => open(b)}
    onkeydown={(e) => e.key === "Enter" && open(b)}
    oncontextmenu={(e) => bookMenu(e, b, () => open(b))}
  >
    <div class="thumb">
      {#if !failed[b.id]}
        <img src={artURL(b.coverPath)} alt="" loading="lazy" onerror={() => (failed[b.id] = true)} />
      {:else}
        <Icon name="book" size={18} />
      {/if}
    </div>
    <div class="text">
      <div class="title" title={b.title}>{b.title}</div>
      {#if pct > 0 && !b.progress.finished}
        <div class="bar"><div class="fill" style:width="{pct}%"></div></div>
      {/if}
    </div>
    <span class="note" class:current>
      {#if b.progress.finished}<Icon name="check" size={14} />{/if}
      {current ? (isPlaying() ? "Playing · " : "Paused · ") : ""}{note(b)}
    </span>
    {#if !(current && isPlaying())}
      <button
        class="icon-btn play"
        title={offsetOf(b) > 0 && !b.progress.finished ? "Resume" : "Play"}
        onclick={(e) => {
          e.stopPropagation();
          call(BookService.Play(b.id));
        }}><Icon name="play" size={16} /></button
      >
    {/if}
  </div>
{/snippet}

<div class="tree" role="tree">
  {#each shelves as a (a.name)}
    {@const ak = authorKey(a)}
    <button class="row author" role="treeitem" aria-selected="false" aria-expanded={isOpen(ak)} onclick={() => toggle(ak)}>
      <span class="chev" class:open={isOpen(ak)}><Icon name="chevron" size={16} /></span>
      <Icon name="artist" size={18} />
      <span class="name">{a.name || "Unknown author"}</span>
      <span class="count">
        {[a.series?.length ? `${a.series.length} series` : "", plural(a.books, "book")].filter(Boolean).join(" · ")}
      </span>
    </button>
    {#if isOpen(ak)}
      {#each a.series ?? [] as s (s.name)}
        {@const sk = seriesKey(a, s.name)}
        <button class="row series" style:--indent={1} role="treeitem" aria-selected="false" aria-expanded={isOpen(sk)} onclick={() => toggle(sk)}>
          <span class="chev" class:open={isOpen(sk)}><Icon name="chevron" size={16} /></span>
          <Icon name="series" size={16} />
          <span class="name">{s.name}</span>
          <span class="count">{plural(s.books?.length ?? 0, "book")}</span>
        </button>
        {#if isOpen(sk)}
          {#each s.books ?? [] as b (b.id)}
            {@render bookRow(b, 2)}
          {/each}
        {/if}
      {/each}
      {#each a.other ?? [] as b (b.id)}
        {@render bookRow(b, 1)}
      {/each}
    {/if}
  {/each}
</div>

<style>
  .tree {
    display: flex;
    flex-direction: column;
    padding: 4px 8px 16px;
  }
  .row {
    --indent: 0;
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 36px;
    padding: 4px 10px 4px calc(10px + var(--indent) * 26px);
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--text);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .row:hover {
    background: var(--hover);
  }
  .author {
    font-weight: 600;
    font-size: 14px;
  }
  .author :global(svg),
  .series :global(svg) {
    color: var(--muted);
    flex: none;
  }
  .chev {
    display: grid;
    place-items: center;
    transition: transform 0.12s;
  }
  .chev.open {
    transform: rotate(90deg);
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .count,
  .note {
    flex: none;
    color: var(--muted);
    font-size: 12px;
    font-weight: 400;
  }
  .note {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .note.current {
    color: var(--accent);
  }
  .book {
    /* line up with the series' names, past the chevron */
    padding-left: calc(10px + var(--indent) * 26px + 26px);
  }
  .thumb {
    width: 32px;
    height: 32px;
    flex: none;
    display: grid;
    place-items: center;
    border-radius: 4px;
    overflow: hidden;
    background: var(--bg);
    color: var(--muted);
  }
  .thumb img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .text {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .title {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .bar {
    height: 3px;
    max-width: 240px;
    border-radius: 2px;
    background: var(--track);
  }
  .fill {
    height: 100%;
    border-radius: 2px;
    background: var(--accent);
  }
  .play {
    visibility: hidden;
    flex: none;
  }
  .book:hover .play,
  .book:focus-within .play {
    visibility: visible;
  }
</style>
