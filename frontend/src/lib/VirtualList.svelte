<script lang="ts" generics="T">
  // Renders only the rows in view, so lists of tens of thousands stay fast.
  // Rows must all be rowHeight pixels tall.
  import type { Snippet } from "svelte";

  let {
    items,
    rowHeight = 30,
    overscan = 8,
    row,
    header,
  }: {
    items: T[];
    rowHeight?: number;
    overscan?: number;
    row: Snippet<[T, number]>;
    header?: Snippet;
  } = $props();

  let viewport: HTMLDivElement;
  let scrollTop = $state(0);
  let height = $state(600);
  let headerHeight = $state(0);

  const start = $derived(Math.max(0, Math.floor((scrollTop - headerHeight) / rowHeight) - overscan));
  const end = $derived(Math.min(items.length, Math.ceil((scrollTop + height) / rowHeight) + overscan));
  const visible = $derived(items.slice(start, end));

  $effect(() => {
    const ro = new ResizeObserver(() => (height = viewport.clientHeight));
    ro.observe(viewport);
    return () => ro.disconnect();
  });

  /** The insertion index (0..items.length) for a pointer at clientY. */
  export function indexAt(clientY: number): number {
    const r = viewport.getBoundingClientRect();
    const y = clientY - r.top + viewport.scrollTop - headerHeight;
    return Math.max(0, Math.min(items.length, Math.round(y / rowHeight)));
  }

  /** Scroll by dy pixels (used to auto-scroll while dragging). */
  export function scrollBy(dy: number) {
    viewport.scrollTop += dy;
  }

  /** The viewport's box on screen. */
  export function rect(): DOMRect {
    return viewport.getBoundingClientRect();
  }

  /** Scroll so item i is visible. */
  export function scrollToIndex(i: number) {
    const top = headerHeight + i * rowHeight;
    if (top < viewport.scrollTop || top + rowHeight > viewport.scrollTop + height) {
      viewport.scrollTop = top - height / 2;
    }
  }
</script>

<div class="viewport" bind:this={viewport} onscroll={() => (scrollTop = viewport.scrollTop)}>
  {#if header}
    <div class="header" bind:clientHeight={headerHeight}>{@render header()}</div>
  {/if}
  <div class="space" style:height="{items.length * rowHeight}px">
    <div class="rows" style:transform="translateY({start * rowHeight}px)">
      {#each visible as item, k (start + k)}
        {@render row(item, start + k)}
      {/each}
    </div>
  </div>
</div>

<style>
  .viewport {
    height: 100%;
    overflow-y: auto;
    position: relative;
  }
  .header {
    position: sticky;
    top: 0;
    z-index: 1;
  }
  .space {
    position: relative;
  }
  .rows {
    position: absolute;
    left: 0;
    right: 0;
    top: 0;
  }
</style>
