<script lang="ts">
  import Icon from "./Icon.svelte";
  import { drag } from "./dragTracks.svelte";
</script>

{#if drag.active}
  <div class="ghost" class:ok={!!drag.target} style:left="{drag.x + 14}px" style:top="{drag.y + 10}px">
    <Icon name="songs" size={14} />
    <span>{drag.label}</span>
    {#if !drag.target}<span class="hint">drop on a playlist</span>{/if}
  </div>
{/if}

<style>
  .ghost {
    position: fixed;
    z-index: 200;
    pointer-events: none;
    display: flex;
    align-items: center;
    gap: 6px;
    max-width: 280px;
    padding: 5px 10px;
    border-radius: 6px;
    background: var(--bg-raised);
    border: 1px solid var(--border);
    box-shadow: 0 6px 20px var(--shadow);
    font-size: 12px;
  }
  .ghost.ok {
    border-color: var(--accent);
  }
  span {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .hint {
    color: var(--muted);
    flex: none;
  }
</style>
