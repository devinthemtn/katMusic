<script lang="ts">
  import FullView from "./lib/FullView.svelte";
  import MiniBar from "./lib/MiniBar.svelte";
  import { startPlayerSync } from "./lib/player.svelte";
  import { startSettingsSync } from "./lib/settings.svelte";
  import { startMorphSync } from "./lib/morph.svelte";

  // Both windows load this bundle; the mini window's URL is /#/mini.
  const isMini = location.hash === "#/mini";
  document.documentElement.classList.toggle("is-mini", isMini);
  startPlayerSync();
  startSettingsSync();
  startMorphSync(isMini ? "mini" : "main");
</script>

{#if isMini}
  <MiniBar />
{:else}
  <FullView />
{/if}
