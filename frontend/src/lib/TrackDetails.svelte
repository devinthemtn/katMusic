<script lang="ts">
  import { backdrop } from "./backdrop";
  import { TagService, UIService } from "../../bindings/katmusic/services";
  import type { Details } from "../../bindings/katmusic/internal/meta/models";
  import Icon from "./Icon.svelte";
  import { details } from "./details.svelte";
  import { artURL, call, fmtTime, showNotice } from "./player.svelte";

  type Field = { key: string; label: string; wide?: boolean; hint?: string };
  const fields: Field[] = [
    { key: "title", label: "Title", wide: true },
    { key: "artist", label: "Artist" },
    { key: "albumArtist", label: "Album artist" },
    { key: "album", label: "Album", wide: true },
    { key: "genre", label: "Genre" },
    { key: "year", label: "Year", hint: "1999" },
    { key: "track", label: "Track", hint: "3 or 3/12" },
    { key: "disc", label: "Disc", hint: "1 or 1/2" },
    { key: "composer", label: "Composer", wide: true },
    { key: "comment", label: "Comment", wide: true },
  ];

  let info = $state<Details | null>(null);
  let orig = $state<Record<string, string>>({});
  let tags = $state<Record<string, string>>({});
  let loadError = $state("");
  let saveError = $state("");
  let saving = $state(false);
  let artFailed = $state(false);
  let box = $state<HTMLDivElement>();

  // load whenever the panel opens on a file
  $effect(() => {
    const path = details.path;
    info = null;
    loadError = saveError = "";
    artFailed = false;
    if (!path) return;
    TagService.Details(path)
      .then((d) => {
        if (details.path !== path) return;
        info = d;
        orig = { ...d.tags } as Record<string, string>;
        tags = { ...orig };
        queueMicrotask(() => box?.querySelector<HTMLInputElement>("input")?.focus());
      })
      .catch((e) => {
        if (details.path === path) loadError = String(e);
      });
  });

  const changed = $derived(Object.fromEntries(Object.entries(tags).filter(([k, v]) => v !== (orig[k] ?? ""))));
  const dirty = $derived(Object.keys(changed).length > 0);
  // tags can be saved: a writable file in a format katMusic reads back
  const canSave = $derived(!!info?.writable && !!info?.editable);

  function close() {
    details.path = "";
  }
  // a click beside the panel closes it only when nothing is unsaved
  function closeIfClean() {
    if (!dirty && !saving) close();
  }

  async function save() {
    if (!info || !dirty || saving || !canSave) return;
    saving = true;
    saveError = "";
    try {
      await TagService.Save(info.path, changed);
      showNotice("Tags saved");
      close();
    } catch (e) {
      saveError = String(e);
    } finally {
      saving = false;
    }
  }

  function key(e: KeyboardEvent) {
    if (!details.path) return;
    if (e.key === "Escape") {
      e.preventDefault();
      close();
    } else if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      save();
    } else if (e.key === "Enter" && (e.target as HTMLElement)?.tagName === "INPUT") {
      e.preventDefault();
      save();
    }
  }

  function fmtSize(n: number): string {
    if (n >= 1 << 30) return `${(n / (1 << 30)).toFixed(2)} GB`;
    if (n >= 1 << 20) return `${(n / (1 << 20)).toFixed(1)} MB`;
    return `${Math.max(1, Math.round(n / 1024))} KB`;
  }

  const facts = $derived.by(() => {
    if (!info) return [];
    const ch = info.channels === 1 ? "Mono" : info.channels === 2 ? "Stereo" : info.channels ? `${info.channels} channels` : "";
    const out: [string, string][] = [
      ["Format", info.format],
      ["Length", fmtTime(info.duration)],
      ["Bitrate", info.bitrate ? `${info.bitrate} kbit/s` : ""],
      ["Sample rate", info.sampleRate ? `${(info.sampleRate / 1000).toFixed(1).replace(/\.0$/, "")} kHz` + (info.bitDepth ? ` · ${info.bitDepth}-bit` : "") : ""],
      ["Channels", ch],
      ["Size", fmtSize(info.size)],
      ["Modified", new Date(info.modified * 1000).toLocaleString()],
      ["Cover", info.hasArt ? "Embedded" : "None embedded"],
    ];
    return out.filter(([, v]) => v);
  });
</script>

<svelte:window onkeydown={key} />

{#if details.path}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="backdrop" use:backdrop={closeIfClean}>
    <div class="box" role="dialog" aria-modal="true" aria-label="Track details" tabindex="-1" bind:this={box}>
      <header>
        {#if !artFailed}
          <img class="art" src={artURL(details.path)} alt="" onerror={() => (artFailed = true)} />
        {:else}
          <div class="art placeholder"><Icon name="note" size={40} /></div>
        {/if}
        <div class="head">
          <h2>{tags.title || orig.title || details.path.split(/[\\/]/).pop()}</h2>
          <div class="sub">{[tags.artist, tags.album].filter(Boolean).join(" · ")}</div>
          <button class="link" title={details.path} onclick={() => call(UIService.ShowInFolder(details.path))}>Show in folder</button>
        </div>
        <button class="icon-btn close" title="Close (Esc)" onclick={close}><Icon name="close" size={18} /></button>
      </header>

      {#if loadError}
        <p class="error">Couldn't read this file: {loadError}</p>
      {:else if !info}
        <p class="muted">Reading…</p>
      {:else}
        {#if !info.editable}
          <p class="muted">katMusic can't edit the tags of {info.format} files yet.</p>
        {:else if !info.writable}
          <p class="muted">This file is read-only, so its tags can't be saved.</p>
        {/if}
        <form class="grid" onsubmit={(e) => e.preventDefault()}>
          {#each fields as f}
            <label class:wide={f.wide}>
              {f.label}
              <input bind:value={tags[f.key]} placeholder={f.hint ?? ""} spellcheck="false" disabled={!canSave} class:edited={tags[f.key] !== (orig[f.key] ?? "")} />
            </label>
          {/each}
          <label class="wide">
            Lyrics
            <textarea bind:value={tags.lyrics} rows="5" disabled={!canSave} class:edited={tags.lyrics !== (orig.lyrics ?? "")}></textarea>
          </label>
        </form>

        <h3>File</h3>
        <dl>
          {#each facts as [k, v]}
            <dt>{k}</dt>
            <dd>{v}</dd>
          {/each}
          <dt>Path</dt>
          <dd class="path">{info.path}</dd>
        </dl>

        {#if saveError}<p class="error">{saveError}</p>{/if}
      {/if}

      <div class="buttons">
        <button class="btn" onclick={close}>{dirty ? "Cancel" : "Close"}</button>
        <button class="btn primary" disabled={!dirty || saving || !canSave} title="Save (Ctrl+Enter)" onclick={save}>
          {saving ? "Saving…" : "Save"}
        </button>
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
    align-items: flex-start;
    gap: 16px;
    margin-bottom: 16px;
  }
  .art {
    width: 120px;
    height: 120px;
    border-radius: 8px;
    object-fit: cover;
    flex: none;
  }
  .placeholder {
    display: grid;
    place-items: center;
    background: var(--track);
    color: var(--muted);
  }
  .head {
    flex: 1;
    min-width: 0;
    padding-top: 4px;
  }
  h2 {
    margin: 0;
    font-size: 18px;
    overflow-wrap: anywhere;
  }
  .sub {
    color: var(--muted);
    margin-top: 4px;
    font-size: 13px;
  }
  .link {
    margin-top: 10px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    font-size: 12px;
    cursor: pointer;
    text-decoration: underline;
  }
  .grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px 14px;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 12px;
    color: var(--muted);
    min-width: 0;
  }
  .wide {
    grid-column: 1 / -1;
  }
  input,
  textarea {
    width: 100%;
    box-sizing: border-box;
    padding: 7px 9px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--bg);
    color: var(--text);
    font: inherit;
    font-size: 14px;
    outline: none;
  }
  textarea {
    resize: vertical;
    font-size: 13px;
    line-height: 1.4;
  }
  input:focus,
  textarea:focus {
    border-color: var(--accent);
  }
  .edited {
    border-left: 3px solid var(--accent);
  }
  input::placeholder {
    color: var(--muted);
    opacity: 0.6;
  }
  h3 {
    margin: 18px 0 6px;
    font-size: 12px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: var(--muted);
  }
  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 4px 14px;
    margin: 0;
    font-size: 12px;
  }
  dt {
    color: var(--muted);
    white-space: nowrap;
  }
  dd {
    margin: 0;
    min-width: 0;
  }
  .path {
    overflow-wrap: anywhere;
    user-select: text;
  }
  .muted {
    color: var(--muted);
  }
  .error {
    color: var(--danger);
    margin: 12px 0 0;
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 18px;
  }
  .primary {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--on-accent);
    font-weight: 600;
  }
  .primary:disabled {
    opacity: 0.5;
    cursor: default;
  }
</style>
