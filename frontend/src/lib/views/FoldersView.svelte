<script lang="ts">
  import { BookService, LibraryService } from "../../../bindings/katmusic/services";
  import Icon from "../Icon.svelte";
  import ViewHeader from "../ViewHeader.svelte";
  import { back, lib } from "../library.svelte";
  import { bk } from "../books.svelte";
  import { call } from "../player.svelte";

  // books: manage audiobook folders instead of music folders
  let { books = false }: { books?: boolean } = $props();
  const svc = $derived(books ? BookService : LibraryService);
  const folders = $derived(books ? bk.folders : lib.folders);
  const scan = $derived(books ? bk.scan : lib.scan);
  const t = $derived(
    books
      ? {
          title: "Audiobook folders",
          sub: "Each folder of audio files (or each .m4b) inside these is a book.",
          empty: "No audiobook folders yet.",
          add: "Add your audiobook folder",
          hint: "Removing a folder forgets its books and where you were in them; your files are not touched.",
        }
      : {
          title: "Music folders",
          sub: "katMusic indexes these folders and watches them for changes.",
          empty: "No music folders yet.",
          add: "Add your music folder",
          hint: `${lib.count.toLocaleString()} tracks indexed. Removing a folder only removes it from the library; your files are not touched.`,
        },
  );

  const isWslMount = (p: string) => /^\/mnt\/[a-z]\//.test(p);
</script>

<ViewHeader title={t.title} subtitle={t.sub} onback={books ? back : undefined}>
  {#snippet actions()}
    <button class="btn" onclick={() => call(svc.ChooseFolder())}><Icon name="add" size={16} /> Add folder</button>
    <button class="btn" disabled={scan.running || !folders.length} onclick={() => call(svc.Rescan())}>
      <Icon name="refresh" size={16} /> Rescan
    </button>
  {/snippet}
</ViewHeader>

<div class="body scroll pad">
  {#if scan.running}
    <div class="progress">
      <div class="label">
        Scanning {scan.folder}…
        {scan.total ? `reading tags ${scan.done.toLocaleString()} / ${scan.total.toLocaleString()}` : `${scan.found.toLocaleString()} files found`}
      </div>
      <div class="bar"><div class="fill" style:width="{scan.total ? (scan.done / scan.total) * 100 : 0}%"></div></div>
    </div>
  {/if}

  {#if folders.length === 0}
    <div class="empty">
      <Icon name={books ? "book" : "folder"} size={44} />
      <p>{t.empty}</p>
      <button class="btn" onclick={() => call(svc.ChooseFolder())}><Icon name="add" size={16} /> {t.add}</button>
    </div>
  {:else}
    <ul class="folders">
      {#each folders as f (f)}
        <li>
          <Icon name="folder" size={18} />
          <span class="path" title={f}>{f}</span>
          {#if isWslMount(f)}
            <span class="note" title="Windows drives mounted in WSL don't report file changes. Use Rescan after adding music.">no live updates</span>
          {/if}
          <button class="icon-btn" title="Remove from library (files are not deleted)" onclick={() => call(svc.RemoveFolder(f))}>
            <Icon name="close" size={16} />
          </button>
        </li>
      {/each}
    </ul>
    <p class="hint">{t.hint}</p>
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
