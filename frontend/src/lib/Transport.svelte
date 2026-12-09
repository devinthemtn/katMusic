<script lang="ts">
  import { PlayerService } from "../../bindings/katmusic/services";
  import Icon from "./Icon.svelte";
  import SkipButton from "./SkipButton.svelte";
  import { call, isPlaying } from "./player.svelte";

  // book: previous/next move by chapter; skips: −15 s / +30 s instead of them
  let { size = 20, book = false, skips = false }: { size?: number; book?: boolean; skips?: boolean } = $props();
</script>

<div class="transport">
  {#if skips}
    <SkipButton seconds={-15} {size} />
  {:else}
    <button class="icon-btn" title={book ? "Previous chapter" : "Previous"} onclick={() => call(PlayerService.Prev())}>
      <Icon name="prev" {size} />
    </button>
  {/if}
  <button
    class="icon-btn play"
    title={isPlaying() ? "Pause" : "Play"}
    onclick={() => call(PlayerService.TogglePause())}
  >
    <Icon name={isPlaying() ? "pause" : "play"} size={size + 4} />
  </button>
  {#if skips}
    <SkipButton seconds={30} {size} />
  {:else}
    <button class="icon-btn" title={book ? "Next chapter" : "Next"} onclick={() => call(PlayerService.Next())}>
      <Icon name="next" {size} />
    </button>
  {/if}
</div>

<style>
  .transport {
    display: flex;
    align-items: center;
    gap: 2px;
  }
</style>
