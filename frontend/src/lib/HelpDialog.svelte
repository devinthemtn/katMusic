<script lang="ts">
  import { backdrop } from "./backdrop";
  import { Browser } from "@wailsio/runtime";
  import { UIService } from "../../bindings/katmusic/services";
  import type { About } from "../../bindings/katmusic/services/models";
  import Icon from "./Icon.svelte";
  import appIcon from "../assets/appicon-96.png";
  import { help, shortcutGroups } from "./shortcuts.svelte";
  import { call } from "./player.svelte";
  import { update } from "./settings.svelte";

  let about = $state<About | null>(null);
  let box = $state<HTMLDivElement>();
  $effect(() => {
    if (!help.open) return;
    if (!about)
      UIService.About()
        .then((a) => {
          about = a;
        })
        .catch(() => {});
    queueMicrotask(() => box?.focus());
  });

  const tips = [
    "Add music folders under Folders, and audiobook folders on the Audiobooks page. Both are watched for changes.",
    "Drop files or folders on the window to play them; drop them on a playlist in the sidebar to add them.",
    "Right-click tracks, albums and books for more: play next, add to a playlist, show in folder…",
    "Audiobooks remember where you stopped, and their own speed. Previous / next move by chapter.",
    "The mini bar: double-click to go back to the full window, scroll to change the volume, right-click for its menu.",
  ];
</script>

{#if help.open}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="backdrop" use:backdrop={() => (help.open = false)}>
    <div class="box" role="dialog" aria-modal="true" aria-label="About katMusic" tabindex="-1" bind:this={box}>
      <header>
        <img src={appIcon} alt="" />
        <div>
          <h2>katMusic</h2>
          <div class="ver">
            Version {about?.version ?? "…"}
            {#if about?.mpvVersion}· {about.mpvVersion.replace(/^mpv\s*/, "libmpv ")}{/if}
            {#if about?.platform}· {about.platform}{/if}
          </div>
        </div>
        <button class="icon-btn close" title="Close (Esc)" onclick={() => (help.open = false)}><Icon name="close" size={18} /></button>
      </header>

      <p class="lead">
        A music and audiobook player with a floating mini bar. Free software (MIT), played by libmpv.
        <button class="link" onclick={() => about && call(Browser.OpenURL(about.repo))}>
          {about?.repo.replace(/^https:\/\//, "") ?? "GitHub"}
        </button>
        — source, releases and issue reports.
      </p>
      {#if update.info}
        <p class="lead">
          <strong>katMusic {update.info.version} is available.</strong>
          <button class="link" onclick={() => update.info && call(Browser.OpenURL(update.info.url))}>Open the release page</button>
        </p>
      {/if}

      <h3>Tips</h3>
      <ul class="tips">
        {#each tips as t}<li>{t}</li>{/each}
      </ul>

      <h3>Keyboard</h3>
      <div class="groups">
        {#each shortcutGroups as g}
          <section>
            <h4>{g.title}</h4>
            <dl>
              {#each g.keys as [k, what]}
                <dt>{#each k.split(" / ") as part, i}{#if i}<span class="sep">/</span>{/if}<kbd>{part}</kbd>{/each}</dt>
                <dd>{what}</dd>
              {/each}
            </dl>
          </section>
        {/each}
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
  .box {
    width: min(620px, calc(100vw - 40px));
    max-height: calc(100vh - 40px);
    overflow-y: auto;
    background: var(--bg-raised);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 18px 22px 20px;
    box-shadow: 0 12px 40px var(--shadow);
    outline: none;
    box-sizing: border-box;
  }
  header {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  header img {
    width: 44px;
    height: 44px;
    border-radius: 8px;
  }
  header > div {
    flex: 1;
    min-width: 0;
  }
  h2 {
    margin: 0;
    font-size: 18px;
  }
  .ver {
    color: var(--muted);
    font-size: 12px;
    margin-top: 2px;
  }
  .close {
    align-self: flex-start;
  }
  .lead {
    margin: 14px 0 4px;
    line-height: 1.5;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    cursor: pointer;
    text-decoration: underline;
  }
  h3 {
    margin: 16px 0 6px;
    font-size: 12px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: var(--muted);
  }
  .tips {
    margin: 0;
    padding-left: 18px;
    line-height: 1.5;
    font-size: 13px;
  }
  .groups {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
    gap: 4px 20px;
  }
  h4 {
    margin: 6px 0 4px;
    font-size: 13px;
  }
  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 5px 12px;
    margin: 0;
    font-size: 12px;
    align-items: baseline;
  }
  dt {
    white-space: nowrap;
  }
  dd {
    margin: 0;
    color: var(--muted);
  }
  kbd {
    display: inline-block;
    padding: 1px 6px;
    border: 1px solid var(--border);
    border-bottom-width: 2px;
    border-radius: 4px;
    background: var(--bg);
    font: inherit;
    font-size: 11px;
  }
  .sep {
    margin: 0 3px;
    color: var(--muted);
  }
</style>
