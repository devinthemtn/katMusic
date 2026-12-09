<script lang="ts">
  import { PlayerService } from "../../bindings/katmusic/services";
  import Icon from "./Icon.svelte";
  import NowPlayingBar from "./NowPlayingBar.svelte";
  import TitleBar from "./TitleBar.svelte";
  import { call, fmtTime, isPlaying, player } from "./player.svelte";

  const tracks = $derived(player.queue.tracks ?? []);
</script>

<div class="full">
  <TitleBar />

  <div class="toolbar">
    <button class="btn" onclick={() => call(PlayerService.ChooseAndPlay(false))}>
      <Icon name="file" size={16} /> Open files
    </button>
    <button class="btn" onclick={() => call(PlayerService.ChooseFolderAndPlay(false))}>
      <Icon name="folder" size={16} /> Open folder
    </button>
    <button class="btn" onclick={() => call(PlayerService.ChooseAndPlay(true))}>Add to queue</button>
    <div class="spacer"></div>
    <span class="count">{tracks.length} tracks</span>
    <button
      class="icon-btn"
      title="Clear queue"
      disabled={!tracks.length}
      onclick={() => call(PlayerService.ClearQueue())}
    >
      <Icon name="clear" size={18} />
    </button>
  </div>

  <main class="queue" data-file-drop-target>
    {#if tracks.length === 0}
      <div class="empty">
        <Icon name="note" size={48} />
        <p>Drop music files or folders here, or use <b>Open files</b>.</p>
        <p class="hint">MP3, FLAC, OGG, Opus, M4A/AAC, WAV, WMA and more.</p>
      </div>
    {:else}
      <table>
        <thead>
          <tr><th class="n">#</th><th>Title</th><th>Artist</th><th>Album</th><th class="d">Time</th><th></th></tr>
        </thead>
        <tbody>
          {#each tracks as t, i (i + t.path)}
            <tr class:current={i === player.queue.current} ondblclick={() => call(PlayerService.JumpTo(i))}>
              <td class="n">
                {#if i === player.queue.current}
                  <Icon name={isPlaying() ? "volume" : "pause"} size={14} />
                {:else}{i + 1}{/if}
              </td>
              <td>{t.title}</td>
              <td>{t.artist}</td>
              <td>{t.album}</td>
              <td class="d">{t.duration ? fmtTime(t.duration) : ""}</td>
              <td class="x">
                <button class="icon-btn" title="Remove" onclick={() => call(PlayerService.RemoveAt(i))}>
                  <Icon name="close" size={14} />
                </button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </main>

  {#if player.error}<div class="toast">{player.error}</div>{/if}

  <NowPlayingBar />
</div>

<style>
  .full {
    height: 100vh;
    display: flex;
    flex-direction: column;
    border: 1px solid var(--border);
    box-sizing: border-box;
  }
  .toolbar {
    flex: none;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 12px;
    border-bottom: 1px solid var(--border);
  }
  .spacer {
    flex: 1;
  }
  .count {
    color: var(--muted);
    font-size: 12px;
  }
  .queue {
    flex: 1;
    overflow: auto;
    position: relative;
  }
  .queue:global(.file-drop-target-active) {
    outline: 2px dashed var(--accent);
    outline-offset: -6px;
  }
  .empty {
    height: 100%;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    color: var(--muted);
    text-align: center;
    gap: 4px;
  }
  .hint {
    font-size: 12px;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 13px;
    table-layout: fixed;
  }
  th {
    position: sticky;
    top: 0;
    background: var(--bg);
    text-align: left;
    font-weight: 500;
    color: var(--muted);
    font-size: 12px;
    padding: 6px 8px;
    border-bottom: 1px solid var(--border);
  }
  td {
    padding: 5px 8px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .n {
    width: 40px;
    text-align: right;
    color: var(--muted);
  }
  .d {
    width: 60px;
    text-align: right;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  th:last-child,
  .x {
    width: 34px;
  }
  .x .icon-btn {
    visibility: hidden;
    padding: 2px;
  }
  tbody tr:hover {
    background: var(--hover);
  }
  tbody tr:hover .x .icon-btn {
    visibility: visible;
  }
  tr.current td {
    color: var(--accent);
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
  }
</style>
