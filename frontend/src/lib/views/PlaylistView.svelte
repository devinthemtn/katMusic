<script lang="ts">
  import { PlayerService, PlaylistService } from "../../../bindings/katmusic/services";
  import type { Item } from "../../../bindings/katmusic/internal/library/models";
  import Icon from "../Icon.svelte";
  import TrackList from "../TrackList.svelte";
  import ViewHeader from "../ViewHeader.svelte";
  import { go } from "../library.svelte";
  import { call, fmtTime, showError } from "../player.svelte";
  import { askName, confirmAction, pickPlaylist, pl } from "../playlists.svelte";
  import { toQueueTrack } from "../dragTracks.svelte";

  let { id }: { id: number } = $props();
  let items = $state<Item[]>([]);
  let missing = $state(false);

  const info = $derived(pl.lists.find((p) => p.id === id));
  const total = $derived(items.reduce((s, t) => s + (t.duration || 0), 0));

  $effect(() => {
    pl.version;
    const pid = id;
    let cancelled = false;
    PlaylistService.Items(pid)
      .then((r) => {
        if (cancelled) return;
        items = r ?? [];
        missing = false;
      })
      .catch(() => {
        if (!cancelled) missing = true;
      });
    return () => {
      cancelled = true;
    };
  });

  function play(i: number) {
    call(PlaylistService.Play(id, i));
  }
  function shuffle() {
    if (!items.length) return;
    // shuffle first, so the queue is shuffled when it's set
    const start = Math.floor(Math.random() * items.length);
    PlayerService.SetShuffle(true).then(() => play(start), showError);
  }
  function move(from: number, to: number) {
    // move locally first so the row doesn't jump back while Go catches up
    const next = [...items];
    const [it] = next.splice(from, 1);
    next.splice(to, 0, it);
    items = next;
    call(PlaylistService.Move(id, from, to));
  }
  async function rename() {
    const name = await askName("Rename playlist", info?.name ?? "");
    if (name) call(PlaylistService.Rename(id, name));
  }
  async function remove() {
    const ok = await confirmAction(
      "Delete playlist?",
      `“${info?.name}” will be deleted. Your music files are not affected.`,
      "Delete",
      true,
    );
    if (!ok) return;
    try {
      await PlaylistService.Delete(id);
      go({ kind: "songs" }, true);
    } catch (e) {
      showError(e);
    }
  }
</script>

{#if missing}
  <div class="empty"><p>This playlist no longer exists.</p></div>
{:else}
  <ViewHeader
    title={info?.name ?? ""}
    subtitle="{items.length} {items.length === 1 ? 'track' : 'tracks'}{total ? ' · ' + fmtTime(total) : ''}"
  >
    {#snippet actions()}
      <button class="btn" disabled={!items.length} onclick={() => play(0)}><Icon name="play" size={16} /> Play</button>
      <button class="icon-btn" title="Shuffle" disabled={!items.length} onclick={shuffle}><Icon name="shuffle" size={18} /></button>
      <button class="icon-btn" title="Add all to queue" disabled={!items.length} onclick={() => call(PlaylistService.Enqueue(id))}>
        <Icon name="queueAdd" size={18} />
      </button>
      <button class="icon-btn" title="Rename" onclick={rename}><Icon name="edit" size={18} /></button>
      <button class="icon-btn" title="Export as M3U" disabled={!items.length} onclick={() => call(PlaylistService.Export(id))}>
        <Icon name="exportFile" size={18} />
      </button>
      <button class="icon-btn" title="Delete playlist" onclick={remove}><Icon name="trash" size={18} /></button>
    {/snippet}
  </ViewHeader>

  <div class="body">
    {#if items.length === 0}
      <div class="empty">
        <Icon name="playlist" size={44} />
        <p>This playlist is empty.</p>
        <p class="hint">Use the <Icon name="playlistAdd" size={13} /> button on any song, album or artist to add music.</p>
      </div>
    {:else}
      <TrackList
        tracks={items}
        onplay={play}
        onmove={move}
        onplaymany={(rows) => call(PlayerService.PlayTracks(rows.map((k) => toQueueTrack(items[k])), 0))}
        onenqueue={(rows) => call(PlayerService.EnqueueTracks(rows.map((k) => toQueueTrack(items[k]))))}
        onremove={(rows) => call(PlaylistService.Remove(id, rows))}
        onaddto={(rows, el) => pickPlaylist(el, rows.map((k) => toQueueTrack(items[k])))}
        removeLabel="Remove from playlist"
      />
    {/if}
  </div>
{/if}
