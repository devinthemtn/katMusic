<script lang="ts">
  import { LibraryService, PlayerService } from "../../../bindings/katmusic/services";
  import type { Track } from "../../../bindings/katmusic/internal/library/models";
  import Icon from "../Icon.svelte";
  import TrackList from "../TrackList.svelte";
  import { sortTracks } from "../sortTracks";
  import ViewHeader from "../ViewHeader.svelte";
  import { enqueue, go, lib, playFrom, toQueue } from "../library.svelte";
  import { pickPlaylist } from "../playlists.svelte";
  import { showError } from "../player.svelte";

  let raw = $state<Track[]>([]);
  // displayed (and played) order: the column sort, if any
  const tracks = $derived(sortTracks(raw, lib.sort.songs));
  let loaded = $state(false);

  $effect(() => {
    const q = lib.search;
    lib.version;
    let cancelled = false;
    const t = setTimeout(() => {
      LibraryService.Tracks(q).then((r) => {
        if (!cancelled) {
          raw = r ?? [];
          loaded = true;
        }
      });
    }, 120);
    return () => {
      cancelled = true;
      clearTimeout(t);
    };
  });

  function shuffleAll() {
    if (!tracks.length) return;
    // shuffle first, so the queue is shuffled when it's set
    const start = Math.floor(Math.random() * tracks.length);
    PlayerService.SetShuffle(true).then(() => playFrom(tracks, start), showError);
  }
</script>

<ViewHeader title="Songs" subtitle={loaded ? `${tracks.length.toLocaleString()} ${lib.search ? "matching" : "tracks"}` : ""} search>
  {#snippet actions()}
    <button class="btn" disabled={!tracks.length} onclick={() => playFrom(tracks, 0)}><Icon name="play" size={16} /> Play all</button>
    <button class="icon-btn" title="Shuffle all" disabled={!tracks.length} onclick={shuffleAll}><Icon name="shuffle" size={18} /></button>
  {/snippet}
</ViewHeader>

<div class="body">
  {#if loaded && tracks.length === 0}
    <div class="empty">
      {#if lib.search}
        <p>No songs match “{lib.search}”.</p>
      {:else}
        <Icon name="songs" size={44} />
        <p>Your library is empty.</p>
        <button class="btn" onclick={() => go({ kind: "folders" })}><Icon name="add" size={16} /> Add a music folder</button>
      {/if}
    </div>
  {:else}
    <TrackList
      {tracks}
      sort={lib.sort.songs}
      onsort={(s) => (lib.sort.songs = s)}
      onplay={(i) => playFrom(tracks, i)}
      onplaymany={(rows) => playFrom(rows.map((k) => tracks[k]), 0)}
      onenqueue={(rows) => enqueue(rows.map((k) => tracks[k]))}
      onaddto={(rows, el) => pickPlaylist(el, rows.map((k) => toQueue(tracks[k])))}
    />
  {/if}
</div>
