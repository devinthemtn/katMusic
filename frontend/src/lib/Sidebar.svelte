<script lang="ts">
  import Icon, { type IconName } from "./Icon.svelte";
  import { go, lib, type View } from "./library.svelte";
  import { player } from "./player.svelte";
  import { createPlaylist, importPlaylists, pl } from "./playlists.svelte";
  import { drag } from "./dragTracks.svelte";
  import { help } from "./shortcuts.svelte";
  import { update } from "./settings.svelte";

  const items: { kind: View["kind"]; label: string; icon: IconName; also?: View["kind"][] }[] = [
    { kind: "queue", label: "Now playing", icon: "queue" },
    { kind: "songs", label: "Songs", icon: "songs" },
    { kind: "favorites", label: "Favorites", icon: "star" },
    { kind: "artists", label: "Artists", icon: "artist", also: ["artist"] },
    { kind: "albums", label: "Albums", icon: "album", also: ["album"] },
    { kind: "books", label: "Audiobooks", icon: "book", also: ["book", "bookfolders"] },
    { kind: "folders", label: "Folders", icon: "folder" },
  ];
  const active = (it: (typeof items)[number]) => lib.view.kind === it.kind || !!it.also?.includes(lib.view.kind);
</script>

<nav class="sidebar">
  {#each items as it}
    <button
      class="item"
      class:active={active(it)}
      data-drop={it.kind === "queue" ? "queue" : undefined}
      class:drop-hover={it.kind === "queue" && drag.target === "queue"}
      onclick={() => go({ kind: it.kind } as View, true)}
    >
      <Icon name={it.icon} size={18} />
      <span>{it.label}</span>
      {#if it.kind === "queue" && (player.queue.tracks?.length ?? 0) > 0}
        <span class="badge">{player.queue.tracks?.length}</span>
      {/if}
    </button>
  {/each}

  <div class="section">
    <span>Playlists</span>
    <button class="icon-btn" title="Import M3U playlist" onclick={importPlaylists}><Icon name="importFile" size={15} /></button>
    <button class="icon-btn" title="New playlist" onclick={createPlaylist}><Icon name="add" size={16} /></button>
  </div>
  <div class="playlists" class:drop-hint={drag.active}>
    {#each pl.lists as p (p.id)}
      <button
        class="item small"
        class:active={lib.view.kind === "playlist" && lib.view.id === p.id}
        data-drop="playlist:{p.id}"
        class:drop-hover={drag.target === `playlist:${p.id}`}
        title="{p.name} · {p.tracks} tracks"
        onclick={() => go({ kind: "playlist", id: p.id }, true)}
      >
        <Icon name="playlist" size={16} />
        <span class="name">{p.name}</span>
      </button>
    {:else}
      <div class="none">{drag.active ? "Create a playlist first" : "No playlists yet"}</div>
    {/each}
  </div>

  {#if update.info}
    <button class="update" title="Open settings to get katMusic {update.info.version}" onclick={() => go({ kind: "settings" }, true)}>
      <Icon name="download" size={14} />
      <span>Update available: {update.info.version}</span>
    </button>
  {/if}
  <div class="status">
    <span class="count">
      {#if lib.scan.running}
        <span class="scanning">
          <span class="spinner"></span>
          Scanning… {lib.scan.total ? `${lib.scan.done}/${lib.scan.total}` : `${lib.scan.found} found`}
        </span>
      {:else}
        {lib.count.toLocaleString()} tracks
      {/if}
    </span>
    <button class="icon-btn help" class:on={help.open} title="About and help (?)" aria-label="About and help" onclick={() => (help.open = true)}>?</button>
    <button class="icon-btn" class:on={lib.view.kind === "settings"} title="Settings" onclick={() => go({ kind: "settings" }, true)}>
      <Icon name="settings" size={16} />
    </button>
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
  .section {
    display: flex;
    align-items: center;
    gap: 2px;
    margin: 14px 0 4px;
    padding-left: 10px;
    font-size: 11px;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--muted);
  }
  .section span {
    flex: 1;
  }
  .section .icon-btn {
    padding: 3px;
    color: var(--muted);
  }
  .section .icon-btn:hover {
    color: var(--text);
  }
  .playlists {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 1px;
  }
  .drop-hover {
    background: color-mix(in srgb, var(--accent) 25%, transparent) !important;
    color: var(--text) !important;
    outline: 1px solid var(--accent);
  }
  .drop-hint .item.small {
    outline: 1px dashed var(--border);
    outline-offset: -1px;
  }
  .item.small {
    padding: 6px 10px;
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .none {
    padding: 4px 10px;
    font-size: 12px;
    color: var(--muted);
  }
  .badge {
    margin-left: auto;
    font-size: 11px;
    color: var(--muted);
    font-weight: 400;
  }
  .update {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 6px 2px 2px;
    padding: 6px 10px;
    border: 1px solid var(--accent);
    border-radius: 6px;
    background: none;
    color: var(--accent);
    font-size: 12px;
    font-weight: 600;
    text-align: left;
    cursor: pointer;
  }
  .update:hover {
    background: var(--hover);
  }
  .status {
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 4px 2px 0 10px;
    font-size: 12px;
    color: var(--muted);
  }
  .status .count {
    flex: 1;
    min-width: 0;
  }
  .status .icon-btn {
    color: var(--muted);
  }
  .help {
    width: 22px;
    height: 22px;
    padding: 0;
    display: grid;
    place-items: center;
    border: 1.5px solid currentColor;
    border-radius: 50%;
    font-size: 12px;
    font-weight: 700;
    line-height: 1;
  }
  .status .icon-btn:hover,
  .status .icon-btn.on {
    color: var(--text);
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
