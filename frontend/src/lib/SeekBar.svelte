<script lang="ts">
  import { PlayerService } from "../../bindings/katmusic/services";
  import { call, player } from "./player.svelte";

  // thin: a 2px line that grows on hover (mini bar); otherwise a normal slider
  let { thin = false }: { thin?: boolean } = $props();

  let dragging = $state(false);
  let dragValue = $state(0);
  let bar: HTMLDivElement;

  const value = $derived(dragging ? dragValue : player.pos);
  const pct = $derived(player.duration > 0 ? Math.min(100, (value / player.duration) * 100) : 0);

  function posFromEvent(e: PointerEvent): number {
    const r = bar.getBoundingClientRect();
    return Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)) * player.duration;
  }
  function down(e: PointerEvent) {
    if (!player.duration) return;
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
    const v = posFromEvent(e);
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
  aria-valuemax={player.duration}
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
