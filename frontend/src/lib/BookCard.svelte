<script lang="ts">
  import type { Book } from "../../bindings/katmusic/internal/library/models";
  import { BookService } from "../../bindings/katmusic/services";
  import Icon from "./Icon.svelte";
  import { go } from "./library.svelte";
  import { artURL, call, isPlaying, player } from "./player.svelte";
  import { bookIdOf, offsetOf } from "./books.svelte";
  import { fmtLength, fraction } from "./bookmath";
  import { bookMenu } from "./bookMenus";

  let { book }: { book: Book } = $props();
  let failed = $state(false);

  const open = () => go({ kind: "book", id: book.id });
  const offset = $derived(offsetOf(book));
  const pct = $derived(fraction(offset, book.duration) * 100);
  const current = $derived(bookIdOf(player.now.context) === book.id);
  const playing = $derived(current && isPlaying());
  const note = $derived(
    book.progress.finished
      ? "Finished"
      : offset > 0
        ? `${fmtLength(Math.max(0, book.duration - offset) / (book.progress.speed || 1))} left`
        : fmtLength(book.duration),
  );

  function playClick(e: MouseEvent) {
    e.stopPropagation();
    call(BookService.Play(book.id)); // resumes (the button is hidden while it plays)
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="card" role="button" tabindex="0" onclick={open} onkeydown={(e) => e.key === "Enter" && open()} oncontextmenu={(e) => bookMenu(e, book, open)}>
  <div class="cover">
    {#if !failed}
      <img src={artURL(book.coverPath)} alt="" loading="lazy" onerror={() => (failed = true)} />
    {:else}
      <div class="ph"><Icon name="book" size={40} /></div>
    {/if}
    {#if book.progress.finished}
      <span class="done" title="Finished"><Icon name="check" size={14} /></span>
    {/if}
    {#if !playing}
      <button class="play" title={offset > 0 && !book.progress.finished ? "Resume" : "Play"} onclick={playClick}>
        <Icon name="play" size={22} />
      </button>
    {/if}
    {#if pct > 0 && !book.progress.finished}
      <div class="bar"><div class="fill" style:width="{pct}%"></div></div>
    {/if}
  </div>
  <div class="t" title={book.title}>{book.title}</div>
  <div class="a" title={book.author}>{book.author || "Unknown author"}</div>
  <div class="a note" class:current>{current ? (playing ? "Playing · " : "Paused · ") : ""}{note}</div>
</div>

<style>
  .card {
    display: flex;
    flex-direction: column;
    gap: 3px;
    padding: 8px;
    border-radius: 8px;
    cursor: pointer;
    min-width: 0;
    content-visibility: auto;
    contain-intrinsic-size: 180px 250px;
  }
  .card:hover {
    background: var(--hover);
  }
  .cover {
    position: relative;
    margin-bottom: 4px;
  }
  img,
  .ph {
    display: block;
    width: 100%;
    aspect-ratio: 1;
    border-radius: 6px;
    object-fit: cover;
    background: var(--track);
  }
  .ph {
    display: grid;
    place-items: center;
    color: var(--muted);
  }
  .done {
    position: absolute;
    top: 6px;
    right: 6px;
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border-radius: 50%;
    background: var(--accent);
    color: var(--on-accent);
  }
  .play {
    position: absolute;
    right: 8px;
    bottom: 12px;
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border: 0;
    border-radius: 50%;
    background: var(--accent);
    color: var(--on-accent);
    box-shadow: 0 2px 8px var(--shadow);
    cursor: pointer;
    opacity: 0;
    transform: translateY(4px);
    transition:
      opacity 0.12s,
      transform 0.12s;
  }
  .card:hover .play,
  .play:focus-visible {
    opacity: 1;
    transform: none;
  }
  .play:hover {
    background: var(--play-hover);
  }
  .bar {
    position: absolute;
    left: 6px;
    right: 6px;
    bottom: 5px;
    height: 4px;
    border-radius: 2px;
    background: color-mix(in srgb, #000 45%, transparent);
    overflow: hidden;
  }
  .fill {
    height: 100%;
    background: var(--accent);
  }
  .t,
  .a {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .t {
    font-weight: 600;
    font-size: 13px;
  }
  .a {
    color: var(--muted);
    font-size: 12px;
  }
  .note.current {
    color: var(--accent);
  }
</style>
