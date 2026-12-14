<script lang="ts">
  import { LibraryService } from "../../../bindings/katmusic/services";
  import type { Album, Track } from "../../../bindings/katmusic/internal/library/models";
  import AlbumCard from "../AlbumCard.svelte";
  import Icon from "../Icon.svelte";
  import TrackList from "../TrackList.svelte";
  import { sortTracks } from "../sortTracks";
  import ViewHeader from "../ViewHeader.svelte";
  import { back, enqueue, lib, playFrom, toQueue } from "../library.svelte";
  import { pickPlaylist } from "../playlists.svelte";

  let { name }: { name: string } = $props();
  let albums = $state<Album[]>([]);
  let raw = $state<Track[]>([]);
  // displayed (and played) order: the column sort, if any
  const tracks = $derived(sortTracks(raw, lib.sort.artist));

  $effect(() => {
    lib.version;
    const n = name;
    let cancelled = false;
    Promise.all([LibraryService.Albums(n), LibraryService.ArtistTracks(n)]).then(([a, t]) => {
      if (cancelled) return;
      albums = a ?? [];
      raw = t ?? [];
    });
    return () => {
      cancelled = true;
    };
  });
</script>

<ViewHeader
  title={name || "Unknown artist"}
  subtitle="{albums.length} {albums.length === 1 ? 'album' : 'albums'} · {tracks.length} tracks"
  onback={back}
>
  {#snippet actions()}
    <button class="btn" disabled={!tracks.length} onclick={() => playFrom(tracks, 0)}><Icon name="play" size={16} /> Play</button>
    <button class="icon-btn" title="Add all to queue" disabled={!tracks.length} onclick={() => enqueue(tracks)}><Icon name="queueAdd" size={18} /></button>
    <button class="icon-btn" title="Add all to playlist" disabled={!tracks.length} onclick={(e) => pickPlaylist(e.currentTarget, tracks.map(toQueue))}><Icon name="playlistAdd" size={18} /></button>
  {/snippet}
</ViewHeader>

<div class="split">
  {#if albums.length > 1}
    <div class="strip">
      {#each albums as album (album.artist + "\u0000" + album.title)}
        <div class="cell"><AlbumCard {album} /></div>
      {/each}
    </div>
  {/if}
  <div class="tracks">
    <TrackList
      {tracks}
      sort={lib.sort.artist}
      onsort={(s) => (lib.sort.artist = s)}
      onplay={(i) => playFrom(tracks, i)}
      onplaymany={(rows) => playFrom(rows.map((k) => tracks[k]), 0)}
      onenqueue={(rows) => enqueue(rows.map((k) => tracks[k]))}
      onaddto={(rows, el) => pickPlaylist(el, rows.map((k) => toQueue(tracks[k])))}
    />
  </div>
</div>

<style>
  .split {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .strip {
    flex: none;
    display: flex;
    gap: 4px;
    overflow-x: auto;
    padding: 0 12px 8px;
  }
  .cell {
    width: 150px;
    flex: none;
  }
  .tracks {
    flex: 1;
    min-height: 0;
    border-top: 1px solid var(--border);
  }
</style>
