<script lang="ts">
  import { LibraryService } from "../../../bindings/katmusic/services";
  import type { Artist } from "../../../bindings/katmusic/internal/library/models";
  import Icon from "../Icon.svelte";
  import VirtualList from "../VirtualList.svelte";
  import ViewHeader from "../ViewHeader.svelte";
  import { go, lib } from "../library.svelte";

  let artists = $state<Artist[]>([]);
  $effect(() => {
    lib.version;
    let cancelled = false;
    LibraryService.Artists().then((r) => {
      if (!cancelled) artists = r ?? [];
    });
    return () => {
      cancelled = true;
    };
  });

  const filtered = $derived.by(() => {
    const words = lib.search.toLowerCase().split(/\s+/).filter(Boolean);
    return words.length ? artists.filter((a) => words.every((w) => a.name.toLowerCase().includes(w))) : artists;
  });
</script>

<ViewHeader title="Artists" subtitle="{filtered.length.toLocaleString()} artists" search />

<div class="body">
  <VirtualList items={filtered} rowHeight={44}>
    {#snippet row(a)}
      <button class="artist" onclick={() => go({ kind: "artist", name: a.name })}>
        <span class="avatar"><Icon name="artist" size={18} /></span>
        <span class="name">{a.name || "Unknown artist"}</span>
        <span class="meta">{a.albums} {a.albums === 1 ? "album" : "albums"} · {a.tracks} {a.tracks === 1 ? "track" : "tracks"}</span>
      </button>
    {/snippet}
  </VirtualList>
</div>

<style>
  .artist {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    height: 44px;
    padding: 0 16px;
    border: 0;
    background: none;
    text-align: left;
    cursor: pointer;
  }
  .artist:hover {
    background: var(--hover);
  }
  .avatar {
    width: 30px;
    height: 30px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--track);
    color: var(--muted);
    flex: none;
  }
  .name {
    flex: 1;
    min-width: 0;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .meta {
    color: var(--muted);
    font-size: 12px;
  }
</style>
