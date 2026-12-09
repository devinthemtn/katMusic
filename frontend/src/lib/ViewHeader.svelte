<script lang="ts">
  import type { Snippet } from "svelte";
  import Icon from "./Icon.svelte";
  import { lib } from "./library.svelte";

  let {
    title,
    subtitle = "",
    search = false,
    onback,
    actions,
  }: {
    title: string;
    subtitle?: string;
    /** Show the shared library search box. */
    search?: boolean;
    onback?: () => void;
    actions?: Snippet;
  } = $props();
</script>

<header class="vh">
  {#if onback}
    <button class="icon-btn" title="Back" onclick={onback}><Icon name="back" size={18} /></button>
  {/if}
  <div class="titles">
    <h1 title={title}>{title}</h1>
    {#if subtitle}<div class="sub">{subtitle}</div>{/if}
  </div>
  <div class="actions">
    {@render actions?.()}
    {#if search}
      <label class="search">
        <Icon name="search" size={16} />
        <input type="search" placeholder="Search library" bind:value={lib.search} spellcheck="false" />
      </label>
    {/if}
  </div>
</header>

<style>
  .vh {
    flex: none;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 12px 16px;
    min-height: 60px;
    box-sizing: border-box;
  }
  .titles {
    min-width: 0;
    flex: 1;
  }
  h1 {
    margin: 0;
    font-size: 20px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .sub {
    color: var(--muted);
    font-size: 12px;
    margin-top: 2px;
  }
  .actions {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .search {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 0 10px;
    height: 32px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--bg-raised);
    color: var(--muted);
  }
  .search:focus-within {
    border-color: var(--accent);
  }
  .search input {
    border: 0;
    outline: 0;
    background: none;
    color: var(--text);
    font: inherit;
    width: 200px;
  }
</style>
