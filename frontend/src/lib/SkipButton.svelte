<script lang="ts">
  import { PlayerService } from "../../bindings/katmusic/services";
  import Icon from "./Icon.svelte";
  import { call } from "./player.svelte";

  /** Seconds to move: negative goes back. */
  let { seconds, size = 20 }: { seconds: number; size?: number } = $props();
  const back = $derived(seconds < 0);
</script>

<button
  class="icon-btn skip"
  title={back ? `Back ${-seconds} seconds` : `Forward ${seconds} seconds`}
  onclick={() => call(PlayerService.SeekBy(seconds))}
>
  <Icon name={back ? "skipBack" : "skipFwd"} {size} />
  <span style:font-size="{Math.max(7, size * 0.34)}px">{Math.abs(seconds)}</span>
</button>

<style>
  .skip {
    position: relative;
  }
  span {
    position: absolute;
    left: 0;
    right: 0;
    top: 56%;
    transform: translateY(-50%);
    text-align: center;
    font-weight: 700;
    pointer-events: none;
    line-height: 1;
  }
</style>
