<script lang="ts">
  import Icon from "./Icon.svelte";
  import { addToPlaylist, newPlaylistWith, picker, pl } from "./playlists.svelte";

  let menu = $state<HTMLDivElement>();
  // keep the menu inside the window
  const pos = $derived.by(() => {
    const w = 240;
    const h = Math.min(360, 44 + pl.lists.length * 32);
    return {
      left: Math.max(8, Math.min(picker.x - w, window.innerWidth - w - 8)),
      top: picker.y + h > window.innerHeight - 8 ? Math.max(8, picker.y - h - 36) : picker.y,
    };
  });

  function close() {
    picker.open = false;
  }
  function choose(id: number) {
    const tracks = picker.tracks;
    close();
    addToPlaylist(id, tracks);
  }
  function newOne() {
    const tracks = picker.tracks;
    close();
    newPlaylistWith(tracks);
  }
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && close()} />

{#if picker.open}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="catcher" onclick={close} oncontextmenu={(e) => (e.preventDefault(), close())}></div>
  <div class="menu" bind:this={menu} style:left="{pos.left}px" style:top="{pos.top}px" role="menu">
    <div class="head">Add {picker.tracks.length === 1 ? "track" : `${picker.tracks.length} tracks`} to…</div>
    <button class="item" role="menuitem" onclick={newOne}><Icon name="add" size={16} /> New playlist…</button>
    {#if pl.lists.length}<div class="sep"></div>{/if}
    <div class="lists">
      {#each pl.lists as p (p.id)}
        <button class="item" role="menuitem" onclick={() => choose(p.id)}>
          <Icon name="playlist" size={16} /> <span>{p.name}</span>
        </button>
      {/each}
    </div>
  </div>
{/if}

<style>
  .catcher {
    position: fixed;
    inset: 0;
    z-index: 50;
  }
  .menu {
    position: fixed;
    z-index: 51;
    width: 240px;
    max-height: 360px;
    display: flex;
    flex-direction: column;
    background: var(--bg-raised);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 4px;
    box-shadow: 0 8px 28px var(--shadow);
  }
  .head {
    font-size: 11px;
    color: var(--muted);
    padding: 6px 10px 4px;
  }
  .lists {
    overflow-y: auto;
  }
  .item {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    height: 32px;
    padding: 0 10px;
    border: 0;
    border-radius: 5px;
    background: none;
    text-align: left;
    cursor: pointer;
  }
  .item span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .item:hover {
    background: var(--hover);
  }
  .sep {
    height: 1px;
    background: var(--border);
    margin: 4px 0;
  }
</style>
