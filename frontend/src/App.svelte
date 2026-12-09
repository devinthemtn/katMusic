<script lang="ts">
  import FullView from "./lib/FullView.svelte";
  import MiniBar from "./lib/MiniBar.svelte";
  import { startPlayerSync } from "./lib/player.svelte";

  // Both windows load this bundle; the mini window's URL is /#/mini.
  const isMini = location.hash === "#/mini";
  document.documentElement.classList.toggle("is-mini", isMini);
  startPlayerSync();
</script>

{#if isMini}
  <MiniBar />
{:else}
  <FullView />
{/if}
