<script lang="ts">
  import Dialog from "./Dialog.svelte";
  import DragGhost from "./DragGhost.svelte";
  import NowPlayingBar from "./NowPlayingBar.svelte";
  import PlaylistPicker from "./PlaylistPicker.svelte";
  import ContextMenu from "./ContextMenu.svelte";
  import { startPlaylistSync } from "./playlists.svelte";
  import { startFavoriteSync } from "./favorites.svelte";
  import { startGainSync } from "./gain.svelte";
  import FavoritesView from "./views/FavoritesView.svelte";
  import PlaylistView from "./views/PlaylistView.svelte";
  import Sidebar from "./Sidebar.svelte";
  import TitleBar from "./TitleBar.svelte";
  import { lib, startLibrarySync } from "./library.svelte";
  import { player } from "./player.svelte";
  import AlbumsView from "./views/AlbumsView.svelte";
  import AlbumView from "./views/AlbumView.svelte";
  import ArtistsView from "./views/ArtistsView.svelte";
  import ArtistView from "./views/ArtistView.svelte";
  import FoldersView from "./views/FoldersView.svelte";
  import QueueView from "./views/QueueView.svelte";
  import SongsView from "./views/SongsView.svelte";
  import SettingsView from "./views/SettingsView.svelte";
  import BooksView from "./views/BooksView.svelte";
  import BookView from "./views/BookView.svelte";
  import { startBookSync } from "./books.svelte";
  import HelpDialog from "./HelpDialog.svelte";
  import TrackDetails from "./TrackDetails.svelte";
  import { onShortcut } from "./shortcuts.svelte";
  import { morph } from "./morph.svelte";

  startLibrarySync();
  startBookSync();
  startPlaylistSync();
  startFavoriteSync();
  startGainSync();
  const v = $derived(lib.view);
</script>

<svelte:window onkeydown={onShortcut} />

<div class="full morph" class:morph-hidden={morph.hidden} class:morph-instant={morph.instant}>
  <TitleBar />
  <div class="middle">
    <Sidebar />
    <section class="content">
      {#if v.kind === "queue"}
        <QueueView />
      {:else if v.kind === "songs"}
        <SongsView />
      {:else if v.kind === "favorites"}
        <FavoritesView />
      {:else if v.kind === "artists"}
        <ArtistsView />
      {:else if v.kind === "artist"}
        {#key v.name}<ArtistView name={v.name} />{/key}
      {:else if v.kind === "albums"}
        <AlbumsView />
      {:else if v.kind === "album"}
        {#key v.artist + "\u0000" + v.title}<AlbumView artist={v.artist} title={v.title} />{/key}
      {:else if v.kind === "playlist"}
        {#key v.id}<PlaylistView id={v.id} />{/key}
      {:else if v.kind === "folders"}
        <FoldersView />
      {:else if v.kind === "books"}
        <BooksView />
      {:else if v.kind === "book"}
        {#key v.id}<BookView id={v.id} />{/key}
      {:else if v.kind === "bookfolders"}
        <FoldersView books />
      {:else if v.kind === "settings"}
        <SettingsView />
      {/if}
    </section>
  </div>

  {#if player.error}<div class="toast">{player.error}</div>
  {:else if player.notice}<div class="toast notice">{player.notice}</div>{/if}

  <NowPlayingBar />
  <PlaylistPicker />
  <ContextMenu />
  <Dialog />
  <HelpDialog />
  <TrackDetails />
  <DragGhost />
</div>

<style>
  .full {
    height: 100vh;
    display: flex;
    flex-direction: column;
    border: 1px solid var(--border);
    box-sizing: border-box;
  }
  .middle {
    flex: 1;
    min-height: 0;
    display: flex;
  }
  .content {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .toast {
    position: fixed;
    bottom: 96px;
    left: 50%;
    transform: translateX(-50%);
    background: #5a1d1d;
    color: #fff;
    padding: 8px 14px;
    border-radius: 6px;
    font-size: 13px;
    box-shadow: 0 4px 16px #0006;
    z-index: 10;
  }
  .toast.notice {
    background: var(--bg-raised);
    color: var(--text);
    border: 1px solid var(--accent);
  }
</style>
