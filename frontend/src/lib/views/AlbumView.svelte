<script lang="ts">
  import { LibraryService } from "../../../bindings/katmusic/services";
  import type { Track } from "../../../bindings/katmusic/internal/library/models";
  import Icon from "../Icon.svelte";
  import TrackList from "../TrackList.svelte";
  import { back, enqueue, go, lib, playFrom, toQueue, VARIOUS } from "../library.svelte";
  import { pickPlaylist } from "../playlists.svelte";
  import { artURL, fmtTime } from "../player.svelte";

  let { artist, title }: { artist: string; title: string } = $props();
  let tracks = $state<Track[]>([]);
  let artFailed = $state(false);

  $effect(() => {
    lib.version;
    const a = artist;
    const t = title;
    let cancelled = false;
    LibraryService.AlbumTracks(a, t).then((r) => {
      if (!cancelled) tracks = r ?? [];
    });
    return () => {
      cancelled = true;
    };
  });

  const year = $derived(tracks.find((t) => t.year)?.year ?? 0);
  const total = $derived(tracks.reduce((s, t) => s + (t.duration || 0), 0));
</script>

<header class="hero">
  <button class="icon-btn back" title="Back" onclick={back}>
    <Icon name="back" size={18} />
  </button>
  {#if tracks.length && !artFailed}
    <img src={artURL(tracks[0].path)} alt="" onerror={() => (artFailed = true)} />
  {:else}
    <div class="ph"><Icon name="album" size={56} /></div>
  {/if}
  <div class="info">
    <div class="kind">Album</div>
    <h1>{title || "Unknown album"}</h1>
    {#if artist === VARIOUS}
      <span class="artist plain">{artist}</span>
    {:else}
      <button class="artist" onclick={() => go({ kind: "artist", name: artist })}>{artist || "Unknown artist"}</button>
    {/if}
    <div class="meta">
      {[year || "", `${tracks.length} tracks`, total ? fmtTime(total) : ""].filter(Boolean).join(" · ")}
    </div>
    <div class="actions">
      <button class="btn" disabled={!tracks.length} onclick={() => playFrom(tracks, 0)}><Icon name="play" size={16} /> Play</button>
      <button class="btn" disabled={!tracks.length} onclick={() => enqueue(tracks)}><Icon name="queueAdd" size={16} /> Add to queue</button>
      <button class="btn" disabled={!tracks.length} onclick={(e) => pickPlaylist(e.currentTarget, tracks.map(toQueue))}><Icon name="playlistAdd" size={16} /> Add to playlist</button>
    </div>
  </div>
</header>

<div class="tracks">
  <TrackList
    {tracks}
    numbers="track"
    showAlbum={false}
    onplay={(i) => playFrom(tracks, i)}
    onplaymany={(rows) => playFrom(rows.map((k) => tracks[k]), 0)}
    onenqueue={(rows) => enqueue(rows.map((k) => tracks[k]))}
    onaddto={(rows, el) => pickPlaylist(el, rows.map((k) => toQueue(tracks[k])))}
  />
</div>

<style>
  .hero {
    flex: none;
    display: flex;
    align-items: flex-end;
    gap: 20px;
    padding: 16px 20px;
    position: relative;
  }
  .back {
    position: absolute;
    top: 10px;
    left: 8px;
  }
  img,
  .ph {
    width: 160px;
    height: 160px;
    border-radius: 8px;
    object-fit: cover;
    background: var(--track);
    flex: none;
    margin-left: 28px;
    box-shadow: 0 8px 24px var(--shadow);
  }
  .ph {
    display: grid;
    place-items: center;
    color: var(--muted);
  }
  .info {
    min-width: 0;
  }
  .kind {
    font-size: 11px;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--muted);
  }
  h1 {
    margin: 4px 0;
    font-size: 26px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .artist {
    border: 0;
    background: none;
    padding: 0;
    font-weight: 600;
    cursor: pointer;
  }
  .artist.plain {
    cursor: default;
  }
  .artist:hover {
    text-decoration: underline;
  }
  .meta {
    color: var(--muted);
    font-size: 12px;
    margin: 4px 0 12px;
  }
  .actions {
    display: flex;
    gap: 8px;
  }
  .tracks {
    flex: 1;
    min-height: 0;
    border-top: 1px solid var(--border);
  }
</style>
