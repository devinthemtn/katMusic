<script lang="ts">
  import { PlayerService } from "../../bindings/katmusic/services";
  import Icon from "./Icon.svelte";
  import { call, isPlaying } from "./player.svelte";

  let { size = 20 }: { size?: number } = $props();
</script>

<div class="transport">
  <button class="icon-btn" title="Previous" onclick={() => call(PlayerService.Prev())}>
    <Icon name="prev" {size} />
  </button>
  <button
    class="icon-btn play"
    title={isPlaying() ? "Pause" : "Play"}
    onclick={() => call(PlayerService.TogglePause())}
  >
    <Icon name={isPlaying() ? "pause" : "play"} size={size + 4} />
  </button>
  <button class="icon-btn" title="Next" onclick={() => call(PlayerService.Next())}>
    <Icon name="next" {size} />
  </button>
</div>

<style>
  .transport {
    display: flex;
    align-items: center;
    gap: 2px;
  }
</style>
