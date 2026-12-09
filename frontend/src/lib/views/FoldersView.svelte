<script lang="ts">
  import { LibraryService } from "../../../bindings/katmusic/services";
  import Icon from "../Icon.svelte";
  import ViewHeader from "../ViewHeader.svelte";
  import { lib } from "../library.svelte";
  import { call } from "../player.svelte";

  const isWslMount = (p: string) => /^\/mnt\/[a-z]\//.test(p);
</script>

<ViewHeader title="Music folders" subtitle="katMusic indexes these folders and watches them for changes.">
  {#snippet actions()}
    <button class="btn" onclick={() => call(LibraryService.ChooseFolder())}><Icon name="add" size={16} /> Add folder</button>
    <button class="btn" disabled={lib.scan.running || !lib.folders.length} onclick={() => call(LibraryService.Rescan())}>
      <Icon name="refresh" size={16} /> Rescan
    </button>
  {/snippet}
</ViewHeader>

<div class="body scroll pad">
  {#if lib.scan.running}
    <div class="progress">
      <div class="label">
        Scanning {lib.scan.folder}…
        {lib.scan.total ? `reading tags ${lib.scan.done.toLocaleString()} / ${lib.scan.total.toLocaleString()}` : `${lib.scan.found.toLocaleString()} files found`}
      </div>
      <div class="bar"><div class="fill" style:width="{lib.scan.total ? (lib.scan.done / lib.scan.total) * 100 : 0}%"></div></div>
    </div>
  {/if}

  {#if lib.folders.length === 0}
    <div class="empty">
      <Icon name="folder" size={44} />
      <p>No music folders yet.</p>
      <button class="btn" onclick={() => call(LibraryService.ChooseFolder())}><Icon name="add" size={16} /> Add your music folder</button>
    </div>
  {:else}
    <ul class="folders">
      {#each lib.folders as f (f)}
        <li>
          <Icon name="folder" size={18} />
          <span class="path" title={f}>{f}</span>
          {#if isWslMount(f)}
            <span class="note" title="Windows drives mounted in WSL don't report file changes. Use Rescan after adding music.">no live updates</span>
          {/if}
          <button class="icon-btn" title="Remove from library (files are not deleted)" onclick={() => call(LibraryService.RemoveFolder(f))}>
            <Icon name="close" size={16} />
          </button>
        </li>
      {/each}
    </ul>
    <p class="hint">{lib.count.toLocaleString()} tracks indexed. Removing a folder only removes it from the library; your files are not touched.</p>
  {/if}
</div>

<style>
  .pad {
    padding: 0 16px 16px;
  }
  .folders {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 8px;
  }
  li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 8px 8px 12px;
    color: var(--muted);
  }
  li + li {
    border-top: 1px solid var(--border);
  }
  .path {
    flex: 1;
    color: var(--text);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .note {
    font-size: 11px;
    border: 1px solid var(--border);
    border-radius: 4px;
    padding: 1px 6px;
  }
  .hint {
    color: var(--muted);
    font-size: 12px;
  }
  .progress {
    margin-bottom: 14px;
  }
  .label {
    font-size: 12px;
    color: var(--muted);
    margin-bottom: 6px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .bar {
    height: 4px;
    background: var(--track);
    border-radius: 2px;
    overflow: hidden;
  }
  .fill {
    height: 100%;
    background: var(--accent);
    transition: width 0.2s;
  }
</style>
