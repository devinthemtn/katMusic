<script lang="ts">
  import { BookService } from "../../../bindings/katmusic/services";
  import type { AuthorShelf, Book } from "../../../bindings/katmusic/internal/library/models";
  import BookCard from "../BookCard.svelte";
  import BookTree from "../BookTree.svelte";
  import Icon from "../Icon.svelte";
  import ViewHeader from "../ViewHeader.svelte";
  import { go, lib } from "../library.svelte";
  import { bk } from "../books.svelte";
  import { call } from "../player.svelte";
  import { bookSorts, sortBooks, type BookSort } from "../bookmath";
  import { openMenu } from "../contextMenu.svelte";

  const filters = [
    { value: "all", label: "All" },
    { value: "inprogress", label: "In progress" },
    { value: "notstarted", label: "Not started" },
    { value: "finished", label: "Finished" },
  ];
  let filter = $state("all");

  // Grid of covers, or Authors (author > series > book), remembered
  const layoutKey = "katmusic.bookLayout";
  let layout = $state<"grid" | "authors">(localStorage.getItem(layoutKey) === "authors" ? "authors" : "grid");
  function setLayout(l: "grid" | "authors") {
    layout = l;
    localStorage.setItem(layoutKey, l);
  }
  let shelves = $state<AuthorShelf[]>([]);

  let list = $state<Book[]>([]);
  let recent = $state<Book[]>([]);
  let loaded = $state(false);

  $effect(() => {
    bk.version;
    const f = filter;
    const q = lib.search;
    const byAuthor = layout === "authors";
    let cancelled = false;
    Promise.all([BookService.Books(f, q), BookService.ContinueListening(), byAuthor ? BookService.Authors(f, q) : null]).then(([b, r, a]) => {
      if (cancelled) return;
      list = b ?? [];
      recent = r ?? [];
      if (a) shelves = a;
      loaded = true;
    });
    return () => {
      cancelled = true;
    };
  });

  const showRecent = $derived(filter === "all" && !lib.search.trim() && recent.length > 0);

  // sort order, remembered between runs
  const sortKey = "katmusic.bookSort";
  let sort = $state<BookSort>((localStorage.getItem(sortKey) as BookSort) || "title");
  const sorted = $derived(sortBooks(list, sort));
  const sortLabel = $derived(bookSorts.find((s) => s.value === sort)?.label ?? "Title");

  function sortMenu(e: MouseEvent) {
    const r = (e.currentTarget as Element).getBoundingClientRect();
    openMenu(
      { clientX: r.left, clientY: r.bottom, preventDefault: () => e.preventDefault() } as MouseEvent,
      bookSorts.map((o) => ({
        label: o.label,
        icon: o.value === sort ? "check" : undefined,
        action: () => {
          sort = o.value;
          localStorage.setItem(sortKey, o.value);
        },
      })),
      "Sort by",
    );
  }
</script>

<ViewHeader title="Audiobooks" subtitle={loaded ? `${list.length.toLocaleString()} books` : ""} search>
  {#snippet actions()}
    <button class="btn" title="Audiobook folders" onclick={() => go({ kind: "bookfolders" })}><Icon name="folder" size={16} /> Folders</button>
  {/snippet}
</ViewHeader>

<div class="body scroll">
  {#if bk.scan.running}
    <div class="scan">
      <span class="spinner"></span>
      Scanning {bk.scan.folder}… {bk.scan.total ? `${bk.scan.done} / ${bk.scan.total} books` : ""}
    </div>
  {/if}

  {#if bk.folders.length === 0}
    <div class="empty">
      <Icon name="book" size={44} />
      <p>Add the folder where you keep audiobooks.</p>
      <p class="small">Each folder of audio files is a book (CD1, CD2… folders are joined up), and so is each .m4b file. katMusic remembers where you stopped in every book.</p>
      <button class="btn" onclick={() => call(BookService.ChooseFolder())}><Icon name="add" size={16} /> Add audiobook folder</button>
    </div>
  {:else}
    {#if showRecent}
      <h2>Continue listening</h2>
      <div class="strip">
        {#each recent as book (book.id)}
          <BookCard {book} />
        {/each}
      </div>
    {/if}

    <div class="chips" role="radiogroup" aria-label="Show">
      {#each filters as f}
        <button role="radio" aria-checked={filter === f.value} class:on={filter === f.value} onclick={() => (filter = f.value)}>{f.label}</button>
      {/each}
      {#if layout === "grid"}
        <button class="sort" title="Sort books" aria-haspopup="menu" onclick={sortMenu}>Sort: {sortLabel} ▾</button>
      {/if}
      <div class="layout" class:alone={layout !== "grid"} role="radiogroup" aria-label="View">
        <button role="radio" aria-checked={layout === "grid"} class:on={layout === "grid"} title="Covers" onclick={() => setLayout("grid")}
          ><Icon name="album" size={16} /></button
        >
        <button role="radio" aria-checked={layout === "authors"} class:on={layout === "authors"} title="By author and series" onclick={() => setLayout("authors")}
          ><Icon name="artist" size={16} /></button
        >
      </div>
    </div>

    {#if loaded && list.length === 0}
      <p class="none">
        {lib.search.trim() ? "No books match your search." : filter === "all" ? (bk.scan.running ? "Looking for books…" : "No books found in your audiobook folders yet.") : "No books here."}
      </p>
    {:else if layout === "authors"}
      <!-- searching opens everything, so matches aren't hidden in closed rows -->
      <BookTree {shelves} expandAll={!!lib.search.trim()} />
    {:else}
      <div class="grid">
        {#each sorted as book (book.id)}
          <BookCard {book} />
        {/each}
      </div>
    {/if}
  {/if}
</div>

<style>
  h2 {
    margin: 4px 16px 4px;
    font-size: 13px;
    font-weight: 600;
    color: var(--muted);
    text-transform: uppercase;
    letter-spacing: 0.06em;
  }
  .strip {
    display: grid;
    grid-auto-flow: column;
    grid-auto-columns: 160px;
    gap: 4px;
    overflow-x: auto;
    padding: 0 8px 8px;
  }
  .chips {
    display: flex;
    gap: 6px;
    padding: 8px 16px 4px;
  }
  .chips button {
    padding: 4px 12px;
    border: 1px solid var(--border);
    border-radius: 14px;
    background: none;
    color: var(--muted);
    font-size: 12px;
    cursor: pointer;
  }
  .chips button:hover {
    color: var(--text);
  }
  .chips .sort {
    margin-left: auto;
    border-color: transparent;
  }
  .chips .sort:hover {
    border-color: var(--border);
  }
  .layout {
    display: flex;
    gap: 2px;
  }
  .layout.alone {
    margin-left: auto;
  }
  .chips .layout button {
    display: grid;
    place-items: center;
    padding: 3px 8px;
  }
  .chips button.on {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--on-accent);
  }
  .none {
    padding: 16px;
    color: var(--muted);
  }
  .small {
    max-width: 420px;
    font-size: 12px;
    text-align: center;
  }
  .scan {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 4px 16px 8px;
    font-size: 12px;
    color: var(--muted);
  }
  .spinner {
    width: 10px;
    height: 10px;
    border: 2px solid var(--track);
    border-top-color: var(--accent);
    border-radius: 50%;
    animation: spin 0.8s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
