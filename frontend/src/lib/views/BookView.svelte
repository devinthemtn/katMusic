<script lang="ts">
  import { BookService, PlayerService, UIService } from "../../../bindings/katmusic/services";
  import type { BookDetail } from "../../../bindings/katmusic/internal/library/models";
  import Icon from "../Icon.svelte";
  import ViewHeader from "../ViewHeader.svelte";
  import { back } from "../library.svelte";
  import { bk, bookIdOf, offsetOf, playingPosition } from "../books.svelte";
  import { artURL, call, fmtTime, isPlaying, player } from "../player.svelte";
  import { chapterAt, chapterLength, fmtLength, fmtSpeed, fraction } from "../bookmath";
  import { bookMenu, speedMenu } from "../bookMenus";

  let { id }: { id: number } = $props();
  let book = $state<BookDetail | null>(null);
  let missing = $state(false);
  let artFailed = $state(false);

  $effect(() => {
    bk.version;
    let cancelled = false;
    BookService.Book(id)
      .then((d) => {
        if (!cancelled) book = d;
      })
      .catch(() => {
        if (!cancelled) missing = true;
      });
    return () => {
      cancelled = true;
    };
  });

  const current = $derived(bookIdOf(player.now.context) === id);
  const playing = $derived(current && isPlaying());
  const pp = $derived(current ? playingPosition() : null);
  const durations = $derived(pp?.durations ?? (book?.fileList ?? []).map((f) => f.duration));
  const chapters = $derived(book?.chapterList ?? []);
  const offset = $derived(book ? offsetOf(book) : 0);
  const speed = $derived(current ? player.now.speed || 1 : book?.progress.speed || 1);
  const curChapter = $derived.by(() => {
    if (!book) return -1;
    if (pp) return pp.chapterIndex;
    if (!book.progress.started || book.progress.finished) return -1;
    return chapterAt(book.chapterList ?? [], book.progress.filePos, book.progress.position);
  });
  const started = $derived(!!book && (offset > 0 || current) && !book.progress.finished);

  function play() {
    if (playing) call(PlayerService.Pause());
    else call(BookService.Play(id));
  }

  /** Progress through chapter i: 0 before it, 1 after it. */
  function chapterDone(i: number): number {
    if (!book || curChapter < 0) return book?.progress.finished ? 1 : 0;
    if (i < curChapter) return 1;
    if (i > curChapter) return 0;
    const c = chapters[i];
    const len = chapterLength(chapters, i, durations);
    const filePos = pp ? pp.filePos : book.progress.filePos;
    const pos = pp ? player.pos : book.progress.position;
    return filePos === c.filePos ? fraction(pos - c.start, len) : 0;
  }
</script>

{#if missing}
  <ViewHeader title="Book not found" onback={back} />
  <div class="body"><p class="pad">It may have been moved or its folder removed.</p></div>
{:else if book}
  <ViewHeader title={book.title} subtitle={book.author} onback={back} />
  <div class="body scroll">
    <div class="top">
      {#if !artFailed}
        <img class="cover" src={artURL(book.coverPath)} alt="" onerror={() => (artFailed = true)} />
      {:else}
        <div class="cover ph"><Icon name="book" size={56} /></div>
      {/if}
      <div class="meta">
        <div class="facts">
          {fmtLength(book.duration)} · {book.chapters} {book.chapters === 1 ? "chapter" : "chapters"}{book.files > 1 ? ` · ${book.files} files` : ""}
        </div>
        <div class="progress">
          {#if book.progress.finished}
            <Icon name="check" size={16} /> Finished
          {:else if started}
            <div class="bar"><div class="fill" style:width="{fraction(offset, book.duration) * 100}%"></div></div>
            <span>{Math.round(fraction(offset, book.duration) * 100)}% · {fmtLength(Math.max(0, book.duration - offset) / speed)} left{speed !== 1 ? ` at ${fmtSpeed(speed)}` : ""}</span>
          {:else}
            Not started
          {/if}
        </div>
        <div class="actions">
          <button class="btn primary" onclick={play}>
            <Icon name={playing ? "pause" : "play"} size={18} />
            {playing ? "Pause" : started ? "Resume" : book.progress.finished ? "Listen again" : "Play"}
          </button>
          {#if started}
            <button class="btn" onclick={() => call(BookService.PlayFromStart(id))}><Icon name="restart" size={16} /> Start over</button>
          {/if}
          <button class="btn" title="Playback speed for this book" onclick={(e) => speedMenu(e, id, speed)}>{fmtSpeed(speed)}</button>
          <button class="icon-btn" title="More" onclick={(e) => bookMenu(e, book!)}><Icon name="drag" size={18} /></button>
        </div>
      </div>
    </div>

    <ol class="chapters">
      {#each chapters as c, i}
        {@const done = chapterDone(i)}
        <li>
          <button class:now={i === curChapter} class:done={done >= 1} onclick={() => call(BookService.PlayChapter(id, i))} title="Play from here">
            <span class="num">{#if i === curChapter && playing}<Icon name="volume" size={14} />{:else}{i + 1}{/if}</span>
            <span class="title">{c.title}</span>
            {#if i === curChapter && done > 0 && done < 1}
              <span class="mini"><span style:width="{done * 100}%"></span></span>
            {/if}
            <span class="len">{fmtTime(chapterLength(chapters, i, durations))}</span>
          </button>
        </li>
      {/each}
    </ol>
    <p class="foot">
      <button class="linkish" onclick={() => call(UIService.ShowInFolder(book!.coverPath))}><Icon name="folder" size={14} /> {book.path}</button>
    </p>
  </div>
{/if}

<style>
  .pad {
    padding: 0 16px;
    color: var(--muted);
  }
  .top {
    display: flex;
    gap: 20px;
    padding: 4px 16px 16px;
    align-items: flex-end;
  }
  .cover {
    width: 180px;
    height: 180px;
    border-radius: 8px;
    object-fit: cover;
    flex: none;
    background: var(--track);
    box-shadow: 0 4px 16px var(--shadow);
  }
  .ph {
    display: grid;
    place-items: center;
    color: var(--muted);
  }
  .meta {
    display: flex;
    flex-direction: column;
    gap: 10px;
    min-width: 0;
    flex: 1;
  }
  .facts {
    color: var(--muted);
    font-size: 13px;
  }
  .progress {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: 13px;
  }
  .progress .bar {
    width: 160px;
    height: 5px;
    border-radius: 3px;
    background: var(--track);
    overflow: hidden;
    flex: none;
  }
  .fill {
    height: 100%;
    background: var(--accent);
  }
  .actions {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .btn.primary {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--on-accent);
  }
  .btn.primary:hover {
    background: var(--play-hover);
  }
  .chapters {
    list-style: none;
    margin: 0;
    padding: 0 8px 8px;
  }
  .chapters button {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 7px 8px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--text);
    text-align: left;
    cursor: pointer;
    font: inherit;
  }
  .chapters button:hover {
    background: var(--hover);
  }
  .chapters button.done {
    color: var(--muted);
  }
  .chapters button.now {
    background: color-mix(in srgb, var(--accent) 14%, transparent);
    color: var(--text);
    font-weight: 600;
  }
  .num {
    width: 28px;
    flex: none;
    text-align: right;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
    font-size: 12px;
    display: flex;
    justify-content: flex-end;
  }
  .now .num {
    color: var(--accent);
  }
  .title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .mini {
    width: 60px;
    height: 3px;
    border-radius: 2px;
    background: var(--track);
    overflow: hidden;
    flex: none;
  }
  .mini span {
    display: block;
    height: 100%;
    background: var(--accent);
  }
  .len {
    color: var(--muted);
    font-size: 12px;
    font-variant-numeric: tabular-nums;
    font-weight: 400;
  }
  .foot {
    padding: 0 16px 16px;
  }
  .linkish {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    border: 0;
    background: none;
    padding: 0;
    color: var(--muted);
    font-size: 12px;
    cursor: pointer;
    text-align: left;
    word-break: break-all;
  }
  .linkish:hover {
    color: var(--text);
    text-decoration: underline;
  }
</style>
