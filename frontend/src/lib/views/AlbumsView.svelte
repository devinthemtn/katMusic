<script lang="ts">
  import { LibraryService } from "../../../bindings/katmusic/services";
  import type { Album } from "../../../bindings/katmusic/internal/library/models";
  import AlbumCard from "../AlbumCard.svelte";
  import ViewHeader from "../ViewHeader.svelte";
  import { lib } from "../library.svelte";

  let albums = $state<Album[]>([]);
  $effect(() => {
    lib.version;
    let cancelled = false;
    LibraryService.Albums("").then((r) => {
      if (!cancelled) albums = r ?? [];
    });
    return () => {
      cancelled = true;
    };
  });

  const filtered = $derived.by(() => {
    const words = lib.search.toLowerCase().split(/\s+/).filter(Boolean);
    if (!words.length) return albums;
    return albums.filter((a) => {
      const hay = `${a.title} ${a.artist}`.toLowerCase();
      return words.every((w) => hay.includes(w));
    });
  });
</script>

<ViewHeader title="Albums" subtitle="{filtered.length.toLocaleString()} albums" search />

<div class="body scroll">
  <div class="grid">
    {#each filtered as album (album.artist + "\u0000" + album.title)}
      <AlbumCard {album} />
    {/each}
  </div>
</div>
