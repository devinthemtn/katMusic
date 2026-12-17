<script lang="ts">
  import { LibraryService, PlayerService } from "../../../bindings/katmusic/services";
  import type { Track } from "../../../bindings/katmusic/internal/library/models";
  import Icon from "../Icon.svelte";
  import TrackList from "../TrackList.svelte";
  import ViewHeader from "../ViewHeader.svelte";
  import { enqueue, lib, playFrom, toQueue } from "../library.svelte";
  import { pickPlaylist } from "../playlists.svelte";
  import { fmtTime, showError } from "../player.svelte";
  import { fav, setFav } from "../favorites.svelte";

  let tracks = $state<Track[]>([]);
  let loaded = $state(false);
  const total = $derived(tracks.reduce((s, t) => s + (t.duration || 0), 0));

  $effect(() => {
    fav.version;
    lib.version;
    let cancelled = false;
    LibraryService.Favorites().then((r) => {
      if (!cancelled) {
        tracks = r ?? [];
        loaded = true;
      }
    }, showError);
    return () => {
      cancelled = true;
    };
  });

  function shuffle() {
    if (!tracks.length) return;
    // shuffle first, so the queue is shuffled when it's set
    const start = Math.floor(Math.random() * tracks.length);
    PlayerService.SetShuffle(true).then(() => playFrom(tracks, start), showError);
  }
</script>

<ViewHeader
  title="Favorites"
  subtitle={loaded ? `${tracks.length} ${tracks.length === 1 ? "song" : "songs"}${total ? " · " + fmtTime(total) : ""}` : ""}
>
  {#snippet actions()}
    <button class="btn" disabled={!tracks.length} onclick={() => playFrom(tracks, 0)}><Icon name="play" size={16} /> Play all</button>
    <button class="icon-btn" title="Shuffle" disabled={!tracks.length} onclick={shuffle}><Icon name="shuffle" size={18} /></button>
  {/snippet}
</ViewHeader>

<div class="body">
  {#if loaded && tracks.length === 0}
    <div class="empty">
      <Icon name="starOutline" size={44} />
      <p>No favorites yet.</p>
      <p class="hint">Click the <Icon name="starOutline" size={13} /> on any song to add it here.</p>
    </div>
  {:else}
    <TrackList
      {tracks}
      onplay={(i) => playFrom(tracks, i)}
      onplaymany={(rows) => playFrom(rows.map((k) => tracks[k]), 0)}
      onenqueue={(rows) => enqueue(rows.map((k) => tracks[k]))}
      onaddto={(rows, el) => pickPlaylist(el, rows.map((k) => toQueue(tracks[k])))}
      onremove={(rows) => setFav(rows.map((k) => tracks[k].path), false)}
      removeLabel="Remove from favorites"
    />
  {/if}
</div>
