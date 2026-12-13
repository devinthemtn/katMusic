<script lang="ts">
  import { UIService } from "../../../bindings/katmusic/services";
  import Icon from "../Icon.svelte";
  import ViewHeader from "../ViewHeader.svelte";
  import { go } from "../library.svelte";
  import { call } from "../player.svelte";
  import { settings, update } from "../settings.svelte";
  import { Browser } from "@wailsio/runtime";

  let checking = $state(false);
  let checkResult = $state("");

  async function checkNow() {
    checking = true;
    checkResult = "";
    try {
      const u = await UIService.CheckForUpdate();
      if (u.err) checkResult = u.err;
      else if (u.available) {
        update.info = u;
        checkResult = `katMusic ${u.version} is available.`;
      } else checkResult = `You have the latest version${u.version ? ` (${u.version})` : ""}.`;
    } catch {
      checkResult = "Couldn't check for updates.";
    } finally {
      checking = false;
    }
  }

  const themes = [
    { value: "system", label: "System" },
    { value: "light", label: "Light" },
    { value: "dark", label: "Dark" },
  ];
</script>

<ViewHeader title="Settings" />

<div class="body settings">
  <section>
    <h3>Appearance</h3>
    <div class="row">
      <div class="label">
        Theme
        <small>“System” follows your desktop's light or dark setting.</small>
      </div>
      <div class="seg" role="radiogroup" aria-label="Theme">
        {#each themes as t}
          <button
            role="radio"
            aria-checked={settings.theme === t.value}
            class:on={settings.theme === t.value}
            onclick={() => call(UIService.SetTheme(t.value))}>{t.label}</button
          >
        {/each}
      </div>
    </div>
  </section>

  <section>
    <h3>Mini bar</h3>
    <label class="row">
      <div class="label">
        Keep on top of other windows
        <small>So the bar can sit on another window's title bar.</small>
      </div>
      <input type="checkbox" class="switch" checked={settings.miniOnTop} onchange={(e) => call(UIService.SetMiniOnTop(e.currentTarget.checked))} />
    </label>
    <label class="row">
      <div class="label">
        Start as the mini bar
        <small>Open katMusic in mini mode instead of the full window.</small>
      </div>
      <input type="checkbox" class="switch" checked={settings.startInMini} onchange={(e) => call(UIService.SetStartInMini(e.currentTarget.checked))} />
    </label>
    <label class="row">
      <div class="label">
        Animate switching
        <small>The window glides into the mini bar and back. Turn off for an instant switch.</small>
      </div>
      <input type="checkbox" class="switch" checked={settings.animateMini} onchange={(e) => call(UIService.SetAnimateMini(e.currentTarget.checked))} />
    </label>
  </section>

  <section>
    <h3>Library</h3>
    <div class="row">
      <div class="label">
        Music folders
        <small>Folders are scanned on start and watched for changes.</small>
      </div>
      <button class="btn" onclick={() => go({ kind: "folders" })}><Icon name="folder" size={16} /> Manage folders</button>
    </div>
    <div class="row">
      <div class="label">
        Audiobook folders
        <small>Kept apart from music. Each folder of files, or each .m4b, is a book; katMusic remembers where you left off.</small>
      </div>
      <button class="btn" onclick={() => go({ kind: "bookfolders" })}><Icon name="book" size={16} /> Manage folders</button>
    </div>
  </section>

  <section>
    <h3>Updates</h3>
    <label class="row">
      <div class="label">
        Check for updates
        <small>Once a day, katMusic asks GitHub for the latest release and tells you when there's a newer one. Nothing is installed for you.</small>
      </div>
      <input type="checkbox" class="switch" checked={settings.checkUpdates} onchange={(e) => call(UIService.SetCheckUpdates(e.currentTarget.checked))} />
    </label>
    <div class="row">
      <div class="label">
        {#if update.info}
          katMusic {update.info.version} is available
          <small>Download it from the release page and run the installer. Your library and settings are kept.</small>
        {:else}
          Check now
          <small>{checkResult || "See whether a newer version is out."}</small>
        {/if}
      </div>
      {#if update.info}
        <button class="btn" onclick={() => update.info && call(Browser.OpenURL(update.info.url))}>Open release page</button>
      {:else}
        <button class="btn" disabled={checking} onclick={checkNow}>{checking ? "Checking…" : "Check now"}</button>
      {/if}
    </div>
  </section>
</div>

<style>
  .settings {
    overflow-y: auto;
    padding: 4px 24px 24px;
    max-width: 680px;
  }
  section {
    margin-bottom: 22px;
  }
  h3 {
    font-size: 12px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: var(--muted);
    margin: 0 0 6px;
  }
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    padding: 12px 14px;
    background: var(--bg-raised);
    border: 1px solid var(--border);
    border-radius: 8px;
    margin-bottom: 6px;
  }
  label.row {
    cursor: pointer;
  }
  .label {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  small {
    color: var(--muted);
    font-size: 12px;
  }
  .seg {
    display: flex;
    flex: none;
    padding: 2px;
    border: 1px solid var(--border);
    border-radius: 7px;
    background: var(--bg);
  }
  .seg button {
    border: 0;
    background: none;
    padding: 5px 12px;
    border-radius: 5px;
    cursor: pointer;
    color: var(--muted);
  }
  .seg button.on {
    background: var(--accent);
    color: var(--on-accent);
    font-weight: 600;
  }
  .switch {
    appearance: none;
    flex: none;
    width: 36px;
    height: 20px;
    margin: 0;
    border-radius: 10px;
    background: var(--track);
    position: relative;
    cursor: pointer;
    transition: background 0.15s;
  }
  .switch::after {
    content: "";
    position: absolute;
    top: 2px;
    left: 2px;
    width: 16px;
    height: 16px;
    border-radius: 50%;
    background: #fff;
    box-shadow: 0 1px 3px #0004;
    transition: transform 0.15s;
  }
  .switch:checked {
    background: var(--accent);
  }
  .switch:checked::after {
    transform: translateX(16px);
  }
  .switch:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
</style>
