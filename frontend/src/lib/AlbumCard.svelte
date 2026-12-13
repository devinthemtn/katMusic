<script lang="ts">
  import type { Album } from "../../bindings/katmusic/internal/library/models";
  import Icon from "./Icon.svelte";
  import { go, VARIOUS } from "./library.svelte";
  import { artURL } from "./player.svelte";
  import { LibraryService, PlayerService, UIService } from "../../bindings/katmusic/services";
  import { startTrackDrag, toQueueTrack } from "./dragTracks.svelte";
  import { openMenu } from "./contextMenu.svelte";
  import { pickPlaylist } from "./playlists.svelte";
  import { call } from "./player.svelte";

  async function albumTracks() {
    const t = await LibraryService.AlbumTracks(album.artist, album.title);
    return (t ?? []).map(toQueueTrack);
  }

  let { album }: { album: Album } = $props();
  let failed = $state(false);

  /** A menu action that runs f with the album's tracks; errors show as a toast. */
  const withTracks = (f: (tracks: Awaited<ReturnType<typeof albumTracks>>) => Promise<unknown> | void) => () =>
    call(
      (async () => {
        const tracks = await albumTracks();
        if (tracks.length) await f(tracks);
      })(),
    );

  function contextMenu(e: MouseEvent) {
    const at = { x: e.clientX, y: e.clientY };
    openMenu(
      e,
      [
        { label: "Play", icon: "play", action: withTracks((t) => PlayerService.PlayTracks(t, 0)) },
        {
          label: "Shuffle",
          icon: "shuffle",
          action: withTracks(async (t) => {
            await PlayerService.SetShuffle(true);
            return PlayerService.PlayTracks(t, Math.floor(Math.random() * t.length));
          }),
        },
        { label: "Play next", icon: "playNext", action: withTracks((t) => PlayerService.PlayNext(t)) },
        { label: "Add to queue", icon: "queueAdd", action: withTracks((t) => PlayerService.EnqueueTracks(t)) },
        { label: "Add to playlist…", icon: "playlistAdd", action: withTracks((t) => pickPlaylist(at, t)) },
        "separator",
        { label: "Open album", icon: "album", action: () => go({ kind: "album", artist: album.artist, title: album.title }) },
        ...(album.artist && album.artist !== VARIOUS ? [{ label: `Go to ${album.artist}`, icon: "artist", action: () => go({ kind: "artist", name: album.artist }) }] : []),
        { label: "Show in folder", icon: "folder", action: withTracks((t) => UIService.ShowInFolder(t[0].path)) },
      ],
      album.title || "Unknown album",
    );
  }
</script>

<button
  class="card"
  onclick={() => go({ kind: "album", artist: album.artist, title: album.title })}
  onpointerdown={(e) => startTrackDrag(e, albumTracks, `${album.title || "Unknown album"} (${album.tracks} tracks)`)}
  ondragstart={(e) => e.preventDefault()}
  oncontextmenu={contextMenu}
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
