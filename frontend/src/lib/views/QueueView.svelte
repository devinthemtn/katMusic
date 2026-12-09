<script lang="ts">
  import { PlayerService } from "../../../bindings/katmusic/services";
  import Icon from "../Icon.svelte";
  import TrackList from "../TrackList.svelte";
  import ViewHeader from "../ViewHeader.svelte";
  import { call, fmtTime, inBook, player, showError } from "../player.svelte";
  import { askName, pickPlaylist } from "../playlists.svelte";
  import { go } from "../library.svelte";
  import { PlaylistService } from "../../../bindings/katmusic/services";

  async function saveQueue() {
    const name = await askName("Save queue as playlist", "", "Save");
    if (name === null) return;
    try {
      const id = await PlaylistService.SaveQueue(name);
      go({ kind: "playlist", id }, true);
    } catch (e) {
      showError(e);
    }
  }

  const tracks = $derived(player.queue.tracks ?? []);
  const total = $derived(tracks.reduce((s, t) => s + (t.duration || 0), 0));
</script>

<ViewHeader title="Now playing" subtitle={tracks.length ? `${tracks.length} tracks${total ? " · " + fmtTime(total) : ""}` : ""}>
  {#snippet actions()}
    <button class="btn" onclick={() => call(PlayerService.ChooseAndPlay(true))}>
      <Icon name="file" size={16} /> Add files
    </button>
    <button class="btn" onclick={() => call(PlayerService.ChooseFolderAndPlay(true))}>
      <Icon name="folder" size={16} /> Add folder
    </button>
    <button class="btn" disabled={!tracks.length} onclick={saveQueue}>
      <Icon name="save" size={16} /> Save as playlist
    </button>
    <button class="icon-btn" title="Clear queue" disabled={!tracks.length} onclick={() => call(PlayerService.ClearQueue())}>
      <Icon name="clear" size={18} />
    </button>
  {/snippet}
</ViewHeader>

<div class="body" data-file-drop-target>
  {#if tracks.length === 0}
    <div class="empty">
      <Icon name="queue" size={44} />
      <p>The queue is empty.</p>
      <p class="hint">Play something from your library, or drop files and folders here.</p>
    </div>
  {:else}
    <TrackList
      {tracks}
      current={player.queue.current}
      inQueue
      onplay={(i) => call(PlayerService.JumpTo(i))}
      onplaymany={(rows) => call(PlayerService.PlayTracks(rows.map((k) => tracks[k]), 0))}
      onremove={inBook() ? undefined : (rows) => call(PlayerService.RemoveMany(rows))}
      onaddto={(rows, el) => pickPlaylist(el, rows.map((k) => tracks[k]))}
      removeLabel="Remove from queue"
    />
  {/if}
</div>
