<script lang="ts">
  import type { Album } from "../../bindings/katmusic/internal/library/models";
  import Icon from "./Icon.svelte";
  import { go } from "./library.svelte";
  import { artURL } from "./player.svelte";
  import { LibraryService } from "../../bindings/katmusic/services";
  import { startTrackDrag, toQueueTrack } from "./dragTracks.svelte";

  async function albumTracks() {
    const t = await LibraryService.AlbumTracks(album.artist, album.title);
    return (t ?? []).map(toQueueTrack);
  }

  let { album }: { album: Album } = $props();
  let failed = $state(false);
</script>

<button
  class="card"
  onclick={() => go({ kind: "album", artist: album.artist, title: album.title })}
  onpointerdown={(e) => startTrackDrag(e, albumTracks, `${album.title || "Unknown album"} (${album.tracks} tracks)`)}
  ondragstart={(e) => e.preventDefault()}
>
  {#if !failed}
    <img src={artURL(album.artPath)} alt="" loading="lazy" onerror={() => (failed = true)} />
  {:else}
    <div class="ph"><Icon name="album" size={40} /></div>
  {/if}
  <div class="t" title={album.title}>{album.title || "Unknown album"}</div>
  <div class="a" title={album.artist}>{album.artist || "Unknown artist"}{album.year ? ` · ${album.year}` : ""}</div>
</button>

<style>
  .card {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 8px;
    border: 0;
    border-radius: 8px;
    background: none;
    text-align: left;
    cursor: pointer;
    min-width: 0;
    content-visibility: auto;
    contain-intrinsic-size: 180px 230px;
  }
  .card:hover {
    background: var(--hover);
  }
  img,
  .ph {
    width: 100%;
    aspect-ratio: 1;
    border-radius: 6px;
    object-fit: cover;
    background: var(--track);
    margin-bottom: 4px;
  }
  .ph {
    display: grid;
    place-items: center;
    color: var(--muted);
  }
  .t,
  .a {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .t {
    font-weight: 600;
    font-size: 13px;
  }
  .a {
    color: var(--muted);
    font-size: 12px;
  }
</style>
