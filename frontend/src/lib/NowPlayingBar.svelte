<script lang="ts">
  import { PlayerService } from "../../bindings/katmusic/services";
  import Icon from "./Icon.svelte";
  import SeekBar from "./SeekBar.svelte";
  import Transport from "./Transport.svelte";
  import SkipButton from "./SkipButton.svelte";
  import { artURL, call, fmtTime, inBook, player } from "./player.svelte";
  import { go } from "./library.svelte";
  import { playingPosition } from "./books.svelte";
  import { fmtLength, fmtSpeed } from "./bookmath";
  import { sleepMenu, speedMenu } from "./bookMenus";
  import { castLabel, castMenu } from "./castMenu.svelte";
  import { openDetails } from "./details.svelte";
  import { canFav, isFav, toggleFav } from "./favorites.svelte";

  let artFailed = $state(false);
  const track = $derived(player.now.track);
  // the audiobook position, while a book plays
  const bp = $derived(playingPosition());
  const speed = $derived(player.now.speed || 1);
  const title = $derived(bp?.chapter?.title || track?.title || "Nothing playing");
  const subtitle = $derived(
    bp
      ? [bp.book.title, bp.book.author, `${fmtLength(Math.max(0, bp.total - bp.offset) / speed)} left`].filter(Boolean).join(" · ")
      : track
        ? [track.artist, track.album].filter(Boolean).join(" · ")
        : "Open files or drop them here",
  );
  $effect(() => {
    track?.path;
    artFailed = false;
  });

  const nextRepeat = { off: "all", all: "one", one: "off" } as const;

  function setVolume(e: Event) {
    const v = Number((e.target as HTMLInputElement).value);
    player.now.volume = v;
    call(PlayerService.SetVolume(v));
  }
</script>

<footer class="np">
  <div class="info">
    <button class="art-btn" title="Details and tags" disabled={!track || !!bp} onclick={() => openDetails(track?.path)}>
      {#if track && !artFailed}
        <img class="art" src={artURL(track.path)} alt="" onerror={() => (artFailed = true)} />
      {:else}
        <div class="art placeholder"><Icon name="note" size={26} /></div>
      {/if}
    </button>
    <div class="text">
      {#if bp}
        <button class="t link" title="Open the book" onclick={() => go({ kind: "book", id: bp.book.id })}>{title}</button>
      {:else if track}
        <button class="t link" title="Details and tags" onclick={() => openDetails(track.path)}>{title}</button>
      {:else}
        <div class="t">{title}</div>
      {/if}
      <div class="a" title={subtitle}>{subtitle}</div>
    </div>
    {#if track && !bp && (isFav(track.path) || canFav(track.path))}
      <button
        class="icon-btn fav"
        class:on={isFav(track.path)}
        title={isFav(track.path) ? "Remove from favorites" : "Add to favorites"}
        onclick={() => toggleFav(track.path)}
      >
        <Icon name={isFav(track.path) ? "star" : "starOutline"} size={18} />
      </button>
    {/if}
  </div>

  <div class="center">
    <div class="row">
      {#if inBook()}
        <button
          class="speed"
          title="Playback speed"
          disabled={!bp}
          onclick={(e) => bp && speedMenu(e, bp.book.id, speed)}>{fmtSpeed(speed)}</button
        >
        <SkipButton seconds={-15} size={20} />
        <Transport size={22} book />
        <SkipButton seconds={30} size={20} />
        <span class="speed-pad"></span>
      {:else}
      <button
        class="icon-btn"
        class:on={player.queue.shuffle}
        title="Shuffle"
        onclick={() => call(PlayerService.SetShuffle(!player.queue.shuffle))}
      >
        <Icon name="shuffle" size={17} />
      </button>
      <Transport size={22} />
      <button
        class="icon-btn"
        class:on={player.queue.repeat !== "off"}
        title="Repeat: {player.queue.repeat}"
        onclick={() => call(PlayerService.SetRepeat(nextRepeat[player.queue.repeat as keyof typeof nextRepeat] ?? "off"))}
      >
        <Icon name={player.queue.repeat === "one" ? "repeatOne" : "repeat"} size={17} />
      </button>
      {/if}
    </div>
    <div class="row seekrow">
      {#if bp}
        <span class="time">{fmtTime(player.pos - bp.chStart)}</span>
        <SeekBar start={bp.chStart} length={bp.chLen} />
        <span class="time" title="Left in this chapter">-{fmtTime(Math.max(0, bp.chLen - (player.pos - bp.chStart)) / speed)}</span>
      {:else}
        <span class="time">{fmtTime(player.pos)}</span>
        <SeekBar />
        <span class="time">{fmtTime(player.duration)}</span>
      {/if}
    </div>
  </div>

  <div class="vol">
    <button
      class="icon-btn cast"
      class:on={!!player.cast.device}
      title={castLabel() ? `Playing on ${castLabel()}` : "Play on a speaker"}
      onclick={castMenu}
    >
      <Icon name={player.cast.device ? "castOn" : "cast"} size={17} />
      {#if castLabel()}<span>{castLabel()}</span>{/if}
    </button>
    <button
      class="icon-btn sleep"
      class:on={player.sleep.active}
      title={player.sleep.active ? `Sleep timer: ${fmtTime(player.sleep.remaining)} left` : "Sleep timer"}
      onclick={sleepMenu}
    >
      <Icon name="sleep" size={17} />
      {#if player.sleep.active}<span>{player.sleep.atEnd ? "end" : fmtTime(player.sleep.remaining)}</span>{/if}
    </button>
    <button class="icon-btn" title="Mute" onclick={() => call(PlayerService.SetMuted(!player.now.muted))}>
      <Icon name={player.now.muted || player.now.volume === 0 ? "mute" : "volume"} size={18} />
    </button>
    <input type="range" min="0" max="100" step="1" value={player.now.volume} oninput={setVolume} aria-label="Volume" />
  </div>
</footer>

<style>
  .np {
    flex: none;
    display: grid;
    grid-template-columns: minmax(180px, 1fr) minmax(300px, 2fr) minmax(140px, 1fr);
    align-items: center;
    gap: 16px;
    padding: 10px 16px;
    background: var(--bg-raised);
    border-top: 1px solid var(--border);
  }
  .info {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .art {
    width: 56px;
    height: 56px;
    border-radius: 6px;
    object-fit: cover;
    flex: none;
  }
  .art-btn {
    flex: none;
    padding: 0;
    border: 0;
    border-radius: 6px;
    background: none;
    color: inherit;
    cursor: pointer;
    line-height: 0;
    transition: filter 0.15s, box-shadow 0.15s;
  }
  .art-btn:hover:not(:disabled) {
    filter: brightness(0.85);
    box-shadow: 0 0 0 2px var(--accent);
  }
  .art-btn:disabled {
    cursor: default;
  }
  .placeholder {
    display: grid;
    place-items: center;
    background: var(--track);
    color: var(--muted);
  }
  .text {
    min-width: 0;
  }
  .fav {
    flex: none;
    margin-left: -4px;
  }
  .fav.on {
    color: var(--accent);
  }
  .t,
  .a {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .t {
    font-weight: 600;
  }
  .a {
    color: var(--muted);
    font-size: 12px;
    margin-top: 2px;
  }
  .center {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .seekrow {
    width: 100%;
  }
  .time {
    font-size: 11px;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
    min-width: 36px;
    text-align: center;
  }
  .vol {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 6px;
  }
  .link {
    display: block;
    max-width: 100%;
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    font-weight: 600;
    color: inherit;
    text-align: left;
    cursor: pointer;
  }
  .link:hover {
    text-decoration: underline;
  }
  .speed {
    min-width: 46px;
    padding: 3px 6px;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: none;
    color: var(--text);
    font-size: 12px;
    font-variant-numeric: tabular-nums;
    cursor: pointer;
  }
  .speed:hover {
    background: var(--hover);
  }
  .speed-pad {
    min-width: 46px;
  }
  .cast {
    display: flex;
    align-items: center;
    gap: 4px;
    min-width: 0;
  }
  .cast span {
    font-size: 11px;
    max-width: 110px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .sleep {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .sleep span {
    font-size: 11px;
    font-variant-numeric: tabular-nums;
  }
  .vol input {
    width: 110px;
    accent-color: var(--accent);
  }
</style>
