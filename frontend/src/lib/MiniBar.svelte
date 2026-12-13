<script lang="ts">
  import { PlayerService, UIService } from "../../bindings/katmusic/services";
  import Icon from "./Icon.svelte";
  import SeekBar from "./SeekBar.svelte";
  import Transport from "./Transport.svelte";
  import { morph } from "./morph.svelte";
  import { artURL, call, fmtTime, inBook, player } from "./player.svelte";

  let artFailed = $state(false);
  const track = $derived(player.now.track);
  // in a book: "chapter file — book"
  const label = $derived(
    !track ? "katMusic" : inBook() ? (track.album ? `${track.title} — ${track.album}` : track.title) : track.artist ? `${track.title} — ${track.artist}` : track.title,
  );
  $effect(() => {
    track?.path; // reset when the track changes
    artFailed = false;
  });

  // Scroll to change volume, 5% per notch.
  function wheel(e: WheelEvent) {
    e.preventDefault();
    const v = Math.max(0, Math.min(100, player.now.volume + (e.deltaY < 0 ? 5 : -5)));
    player.now.volume = v;
    call(PlayerService.SetVolume(v));
  }

  // The title scrolls when it doesn't fit.
  let titleBox: HTMLDivElement;
  let titleText: HTMLSpanElement;
  let overflow = $state(0);
  $effect(() => {
    label;
    queueMicrotask(() => {
      if (titleBox && titleText) overflow = Math.max(0, titleText.scrollWidth - titleBox.clientWidth);
    });
  });
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  class="mini morph"
  class:morph-hidden={morph.hidden}
  class:morph-instant={morph.instant}
  ondblclick={() => call(UIService.ExitMini())}
  onwheel={wheel}
  title={track ? `${label}${player.cast.device ? `\non ${player.cast.device.name}` : ""}\n${fmtTime(player.pos)} / ${fmtTime(player.duration)} · vol ${Math.round(player.now.volume)}%` : "Right-click for menu"}
>
  {#if track && !artFailed}
    <img class="art" src={artURL(track.path)} alt="" onerror={() => (artFailed = true)} />
  {:else}
    <div class="art placeholder"><Icon name="note" size={14} /></div>
  {/if}

  <div class="title" bind:this={titleBox}>
    <span
      bind:this={titleText}
      class:scroll={overflow > 0}
      style:--shift="-{overflow}px"
      style:--dur="{Math.max(6, overflow / 15)}s">{label}</span
    >
  </div>

  <div class="controls">
    <Transport size={16} skips={inBook()} />
    {#if player.cast.device}
      <span class="casting" title="Playing on {player.cast.device.name}"><Icon name="castOn" size={13} /></span>
    {/if}
    <button class="icon-btn" title="Full window" onclick={() => call(UIService.ExitMini())}>
      <Icon name="expand" size={15} />
    </button>
  </div>

  <div class="seekline"><SeekBar thin /></div>
</div>

<style>
  .casting {
    display: grid;
    place-items: center;
    color: var(--accent);
  }
  .mini {
    --wails-draggable: drag;
    --custom-contextmenu: mini;
    position: relative;
    height: 100vh;
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 0 4px;
    background: var(--bg-raised);
    border: 1px solid var(--border);
    box-sizing: border-box;
    overflow: hidden;
    user-select: none;
    cursor: default;
  }
  .art {
    width: 24px;
    height: 24px;
    border-radius: 3px;
    object-fit: cover;
    flex: none;
  }
  .placeholder {
    display: grid;
    place-items: center;
    background: var(--track);
    color: var(--muted);
  }
  .title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    font-size: 12px;
    mask-image: linear-gradient(to right, #000 90%, transparent);
  }
  .title span {
    display: inline-block;
  }
  .title span.scroll {
    animation: marquee var(--dur) ease-in-out infinite alternate;
  }
  @keyframes marquee {
    0%,
    15% {
      transform: translateX(0);
    }
    85%,
    100% {
      transform: translateX(var(--shift));
    }
  }
  .controls {
    --wails-draggable: no-drag;
    display: flex;
    align-items: center;
    flex: none;
  }
  .controls :global(.icon-btn) {
    padding: 3px;
  }
  .seekline {
    position: absolute;
    left: 0;
    right: 0;
    bottom: 0;
    display: flex;
  }
</style>
