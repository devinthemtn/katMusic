<script lang="ts">
  import { PlayerService } from "../../bindings/katmusic/services";
  import { call, player } from "./player.svelte";

  // thin: a 2px line that grows on hover (mini bar); otherwise a normal slider.
  // start/length limit the bar to part of the file (an audiobook chapter).
  let { thin = false, start = 0, length = 0 }: { thin?: boolean; start?: number; length?: number } = $props();
  const span = $derived(length > 0 ? length : player.duration);

  let dragging = $state(false);
  let dragValue = $state(0);
  let bar: HTMLDivElement;

  const value = $derived(dragging ? dragValue : player.pos - start);
  const pct = $derived(span > 0 ? Math.min(100, Math.max(0, (value / span) * 100)) : 0);

  function posFromEvent(e: PointerEvent): number {
    const r = bar.getBoundingClientRect();
    return Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)) * span;
  }
  function down(e: PointerEvent) {
    if (!span) return;
    e.stopPropagation();
    bar.setPointerCapture(e.pointerId);
    dragging = true;
    dragValue = posFromEvent(e);
  }
  function move(e: PointerEvent) {
    if (dragging) dragValue = posFromEvent(e);
  }
  function up(e: PointerEvent) {
    if (!dragging) return;
    dragging = false;
    const v = start + posFromEvent(e);
    player.pos = v;
    call(PlayerService.Seek(v));
  }
</script>

<div
  class="seek"
  class:thin
  class:dragging
  bind:this={bar}
  onpointerdown={down}
  onpointermove={move}
  onpointerup={up}
  role="slider"
  aria-label="Seek"
  aria-valuemin={0}
  aria-valuemax={span}
  aria-valuenow={value}
  tabindex="-1"
>
  <div class="track"><div class="fill" style:width="{pct}%"></div></div>
</div>

<style>
  .seek {
    --wails-draggable: no-drag;
    position: relative;
    height: 14px;
    display: flex;
    align-items: center;
    cursor: pointer;
    flex: 1;
  }
  .track {
    width: 100%;
    height: 4px;
    border-radius: 2px;
    background: var(--track);
    overflow: hidden;
    transition: height 0.12s;
  }
  .fill {
    height: 100%;
    background: var(--accent);
  }
  .seek:hover .track,
  .seek.dragging .track {
    height: 6px;
  }
  .thin {
    height: 6px;
    align-items: flex-end;
  }
  .thin .track {
    height: 2px;
    border-radius: 0;
  }
  .thin:hover .track,
  .thin.dragging .track {
    height: 5px;
  }
</style>
