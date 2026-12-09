<script lang="ts">
  import { UIService } from "../../bindings/katmusic/services";
  import Icon from "./Icon.svelte";
  import { call } from "./player.svelte";
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<header class="titlebar" ondblclick={() => call(UIService.ToggleMaximise())}>
  <div class="brand"><Icon name="note" size={16} /> katMusic</div>
  <div class="buttons" ondblclick={(e) => e.stopPropagation()}>
    <button class="icon-btn" title="Mini bar (stays on top)" onclick={() => call(UIService.EnterMini())}>
      <Icon name="mini" size={16} />
    </button>
    <button class="icon-btn" title="Minimise" onclick={() => call(UIService.Minimise())}>
      <Icon name="minimise" size={16} />
    </button>
    <button class="icon-btn" title="Maximise" onclick={() => call(UIService.ToggleMaximise())}>
      <Icon name="maximise" size={16} />
    </button>
    <button class="icon-btn close" title="Quit" onclick={() => call(UIService.Quit())}>
      <Icon name="close" size={16} />
    </button>
  </div>
</header>

<style>
  .titlebar {
    --wails-draggable: drag;
    height: 36px;
    flex: none;
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0 4px 0 12px;
    background: var(--bg-raised);
    border-bottom: 1px solid var(--border);
    user-select: none;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 600;
    font-size: 13px;
    color: var(--muted);
  }
  .buttons {
    --wails-draggable: no-drag;
    display: flex;
    gap: 2px;
  }
  .close:hover {
    background: #c42b1c;
    color: #fff;
  }
</style>
