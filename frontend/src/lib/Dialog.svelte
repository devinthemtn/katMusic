<script lang="ts">
  import { backdrop } from "./backdrop";
  import { dialog } from "./playlists.svelte";

  let input = $state<HTMLInputElement>();
  let value = $state("");
  let author = $state("");

  $effect(() => {
    const d = dialog.current;
    if (d?.kind === "prompt" || d?.kind === "names") {
      value = d.kind === "prompt" ? d.value : d.name;
      if (d.kind === "names") author = d.author;
      queueMicrotask(() => input?.select());
    }
  });

  function close(ok: boolean, auto = false) {
    const d = dialog.current;
    if (!d) return;
    dialog.current = null;
    if (d.kind === "prompt") d.resolve(ok ? value.trim() || null : null);
    else if (d.kind === "names") d.resolve(auto ? "auto" : ok ? { name: value.trim(), author: author.trim() } : null);
    else d.resolve(ok);
  }

  function key(e: KeyboardEvent) {
    if (!dialog.current) return;
    if (e.key === "Escape") close(false);
    if (e.key === "Enter") close(true);
  }
</script>

<svelte:window onkeydown={key} />

{#if dialog.current}
  {@const d = dialog.current}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="backdrop" use:backdrop={() => close(false)}>
    <div class="dialog" role="dialog" tabindex="-1" aria-modal="true" aria-label={d.title}>
      <h2>{d.title}</h2>
      {#if d.kind === "prompt"}
        <input bind:this={input} bind:value spellcheck="false" />
      {:else if d.kind === "names"}
        <label>Title <input bind:this={input} bind:value spellcheck="false" /></label>
        <label>Author <input bind:value={author} spellcheck="false" /></label>
      {:else}
        <p>{d.message}</p>
      {/if}
      <div class="buttons">
        {#if d.kind === "names" && d.edited}
          <button class="btn auto" title="Use the names from the tags and folder again" onclick={() => close(false, true)}>Use automatic</button>
        {/if}
        <button class="btn" onclick={() => close(false)}>Cancel</button>
        <button
          class="btn primary"
          class:danger={d.kind === "confirm" && d.danger}
          disabled={(d.kind === "prompt" || d.kind === "names") && !value.trim()}
          onclick={() => close(true)}>{d.kind === "names" ? "Save" : d.ok}</button
        >
      </div>
    </div>
  </div>
{/if}

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    background: #0008;
    display: grid;
    place-items: center;
    z-index: 100;
  }
  .dialog {
    width: 360px;
    background: var(--bg-raised);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 18px;
    box-shadow: 0 12px 40px var(--shadow);
  }
  h2 {
    margin: 0 0 12px;
    font-size: 16px;
  }
  p {
    margin: 0 0 4px;
    color: var(--muted);
  }
  input {
    width: 100%;
    box-sizing: border-box;
    padding: 8px 10px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--bg);
    color: var(--text);
    font: inherit;
    outline: none;
  }
  input:focus {
    border-color: var(--accent);
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin-bottom: 10px;
    font-size: 12px;
    color: var(--muted);
  }
  label input {
    font-size: 14px;
  }
  .auto {
    margin-right: auto;
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 16px;
  }
  .primary {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--on-accent);
    font-weight: 600;
  }
  .primary.danger {
    background: #c42b1c;
    border-color: #c42b1c;
    color: #fff;
  }
</style>
