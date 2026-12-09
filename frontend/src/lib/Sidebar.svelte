<script lang="ts">
  import Icon, { type IconName } from "./Icon.svelte";
  import { go, lib, type View } from "./library.svelte";
  import { player } from "./player.svelte";

  const items: { kind: View["kind"]; label: string; icon: IconName; also?: View["kind"][] }[] = [
    { kind: "queue", label: "Now playing", icon: "queue" },
    { kind: "songs", label: "Songs", icon: "songs" },
    { kind: "artists", label: "Artists", icon: "artist", also: ["artist"] },
    { kind: "albums", label: "Albums", icon: "album", also: ["album"] },
    { kind: "folders", label: "Folders", icon: "folder" },
  ];
  const active = (it: (typeof items)[number]) => lib.view.kind === it.kind || !!it.also?.includes(lib.view.kind);
</script>

<nav class="sidebar">
  {#each items as it}
    <button class="item" class:active={active(it)} onclick={() => go({ kind: it.kind } as View, true)}>
      <Icon name={it.icon} size={18} />
      <span>{it.label}</span>
      {#if it.kind === "queue" && (player.queue.tracks?.length ?? 0) > 0}
        <span class="badge">{player.queue.tracks?.length}</span>
      {/if}
    </button>
  {/each}

  <div class="status">
    {#if lib.scan.running}
      <div class="scanning">
        <span class="spinner"></span>
        Scanning… {lib.scan.total ? `${lib.scan.done}/${lib.scan.total}` : `${lib.scan.found} found`}
      </div>
    {:else}
      {lib.count.toLocaleString()} tracks
    {/if}
  </div>
</nav>

<style>
  .sidebar {
    width: 190px;
    flex: none;
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 10px 8px;
    border-right: 1px solid var(--border);
    background: var(--bg-raised);
    box-sizing: border-box;
  }
  .item {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 10px;
    border: 0;
    border-radius: 6px;
    background: none;
    text-align: left;
    cursor: pointer;
    color: var(--muted);
  }
  .item:hover {
    background: var(--hover);
    color: var(--text);
  }
  .item.active {
    background: var(--hover);
    color: var(--text);
    font-weight: 600;
  }
  .item.active :global(svg) {
    color: var(--accent);
  }
  .badge {
    margin-left: auto;
    font-size: 11px;
    color: var(--muted);
    font-weight: 400;
  }
  .status {
    margin-top: auto;
    padding: 8px 10px;
    font-size: 12px;
    color: var(--muted);
  }
  .scanning {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .spinner {
    width: 10px;
    height: 10px;
    border: 2px solid var(--track);
    border-top-color: var(--accent);
    border-radius: 50%;
    animation: spin 0.8s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
