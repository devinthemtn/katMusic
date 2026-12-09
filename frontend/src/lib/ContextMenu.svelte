<script lang="ts">
  import Icon from "./Icon.svelte";
  import { closeMenu, menu, type MenuItem } from "./contextMenu.svelte";
  import { tick } from "svelte";

  let el = $state<HTMLDivElement>();
  let size = $state({ w: 220, h: 0 });

  // keep the menu inside the window: flip left/up near the edges
  const pos = $derived({
    left: menu.x + size.w > window.innerWidth - 8 ? Math.max(8, menu.x - size.w) : menu.x,
    top: menu.y + size.h > window.innerHeight - 8 ? Math.max(8, menu.y - size.h) : menu.y,
  });

  $effect(() => {
    if (!menu.open) return;
    menu.items; // re-measure for new items
    tick().then(() => {
      if (!el) return;
      size = { w: el.offsetWidth, h: el.offsetHeight };
      el.querySelector<HTMLButtonElement>("button:not(:disabled)")?.focus({ preventScroll: true });
    });
  });

  function run(item: Exclude<MenuItem, "separator">) {
    closeMenu();
    item.action();
  }

  function keydown(e: KeyboardEvent) {
    if (!menu.open) return;
    if (e.key === "Escape") {
      e.preventDefault();
      closeMenu();
    } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const buttons = [...(el?.querySelectorAll<HTMLButtonElement>("button:not(:disabled)") ?? [])];
      if (!buttons.length) return;
      const i = buttons.indexOf(document.activeElement as HTMLButtonElement);
      const next = e.key === "ArrowDown" ? (i + 1) % buttons.length : (i - 1 + buttons.length) % buttons.length;
      buttons[next].focus();
    }
  }
</script>

<svelte:window onkeydown={keydown} onblur={closeMenu} onresize={closeMenu} />

{#if menu.open}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="catcher" onpointerdown={closeMenu} oncontextmenu={(e) => (e.preventDefault(), closeMenu())} onwheel={closeMenu}></div>
  <div class="menu" bind:this={el} style:left="{pos.left}px" style:top="{pos.top}px" role="menu">
    {#if menu.title}<div class="head">{menu.title}</div>{/if}
    {#each menu.items as item, i (i)}
      {#if item === "separator"}
        <div class="sep"></div>
      {:else}
        <button class="item" class:danger={item.danger} role="menuitem" disabled={item.disabled} onclick={() => run(item)}>
          <span class="ic">{#if item.icon}<Icon name={item.icon as any} size={16} />{/if}</span>
          <span class="label">{item.label}</span>
        </button>
      {/if}
    {/each}
  </div>
{/if}

<style>
  .catcher {
    position: fixed;
    inset: 0;
    z-index: 60;
  }
  .menu {
    position: fixed;
    z-index: 61;
    min-width: 200px;
    max-width: 320px;
    background: var(--bg-raised);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 4px;
    box-shadow: 0 8px 28px #0009;
    font-size: 13px;
  }
  .head {
    font-size: 11px;
    color: var(--muted);
    padding: 6px 10px 4px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .item {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    height: 30px;
    padding: 0 10px 0 8px;
    border: 0;
    border-radius: 5px;
    background: none;
    text-align: left;
    cursor: pointer;
    outline: none;
  }
  .ic {
    width: 16px;
    display: flex;
    color: var(--muted);
  }
  .label {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .item:hover:not(:disabled),
  .item:focus-visible {
    background: var(--hover);
  }
  .item:disabled {
    opacity: 0.45;
    cursor: default;
  }
  .danger,
  .danger .ic {
    color: var(--danger, #ff6b6b);
  }
  .sep {
    height: 1px;
    background: var(--border);
    margin: 4px 0;
  }
</style>
