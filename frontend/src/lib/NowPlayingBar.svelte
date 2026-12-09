<script lang="ts">
  import { PlayerService } from "../../bindings/katmusic/services";
  import Icon from "./Icon.svelte";
  import SeekBar from "./SeekBar.svelte";
  import Transport from "./Transport.svelte";
  import { artURL, call, fmtTime, player } from "./player.svelte";

  let artFailed = $state(false);
  const track = $derived(player.now.track);
  $effect(() => {
    track?.path;
    artFailed = false;
  });

  const nextRepeat = { off: "all", all: "one", one: "off" } as const;

  function setVolume(e: Event) {
    const v = Number((e.target as HTMLInputElement).value);
    player.now.volume = v;
    call(PlayerService.SetVolume(v));
  }
</script>

<footer class="np">
  <div class="info">
    {#if track && !artFailed}
      <img class="art" src={artURL(track.path)} alt="" onerror={() => (artFailed = true)} />
    {:else}
      <div class="art placeholder"><Icon name="note" size={26} /></div>
    {/if}
    <div class="text">
      <div class="t">{track?.title ?? "Nothing playing"}</div>
      <div class="a">{track ? [track.artist, track.album].filter(Boolean).join(" · ") : "Open files or drop them here"}</div>
    </div>
  </div>

  <div class="center">
    <div class="row">
      <button
        class="icon-btn"
        class:on={player.queue.shuffle}
        title="Shuffle"
        onclick={() => call(PlayerService.SetShuffle(!player.queue.shuffle))}
      >
        <Icon name="shuffle" size={17} />
      </button>
      <Transport size={22} />
      <button
        class="icon-btn"
        class:on={player.queue.repeat !== "off"}
        title="Repeat: {player.queue.repeat}"
        onclick={() => call(PlayerService.SetRepeat(nextRepeat[player.queue.repeat as keyof typeof nextRepeat] ?? "off"))}
      >
        <Icon name={player.queue.repeat === "one" ? "repeatOne" : "repeat"} size={17} />
      </button>
    </div>
    <div class="row seekrow">
      <span class="time">{fmtTime(player.pos)}</span>
      <SeekBar />
      <span class="time">{fmtTime(player.duration)}</span>
    </div>
  </div>

  <div class="vol">
    <button class="icon-btn" title="Mute" onclick={() => call(PlayerService.SetMuted(!player.now.muted))}>
      <Icon name={player.now.muted || player.now.volume === 0 ? "mute" : "volume"} size={18} />
    </button>
    <input type="range" min="0" max="100" step="1" value={player.now.volume} oninput={setVolume} aria-label="Volume" />
  </div>
</footer>

<style>
  .np {
    flex: none;
    display: grid;
    grid-template-columns: minmax(180px, 1fr) minmax(300px, 2fr) minmax(140px, 1fr);
    align-items: center;
    gap: 16px;
    padding: 10px 16px;
    background: var(--bg-raised);
    border-top: 1px solid var(--border);
  }
  .info {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .art {
    width: 56px;
    height: 56px;
    border-radius: 6px;
    object-fit: cover;
    flex: none;
  }
  .placeholder {
    display: grid;
    place-items: center;
    background: var(--track);
    color: var(--muted);
  }
  .text {
    min-width: 0;
  }
  .t,
  .a {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .t {
    font-weight: 600;
  }
  .a {
    color: var(--muted);
    font-size: 12px;
    margin-top: 2px;
  }
  .center {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .seekrow {
    width: 100%;
  }
  .time {
    font-size: 11px;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
    min-width: 36px;
    text-align: center;
  }
  .vol {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 6px;
  }
  .vol input {
    width: 110px;
    accent-color: var(--accent);
  }
</style>
