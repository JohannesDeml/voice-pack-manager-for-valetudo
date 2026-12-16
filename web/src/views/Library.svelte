<script lang="ts">
  import CatalogDialog from '../components/CatalogDialog.svelte';
  import Icon from '../components/Icon.svelte';
  import ImportDialog from '../components/ImportDialog.svelte';
  import Menu from '../components/Menu.svelte';
  import type { PackSummary } from '../lib/api';
  import { languageName, relativeTime } from '../lib/format';
  import { api } from '../lib/api';
  import { openPackDialog, packMenu } from '../lib/packActions.svelte';
  import { openInstall } from '../lib/robot.svelte';
  import { href, library, refreshPacks, toastError } from '../lib/state.svelte';

  const official = $derived(library.packs.filter((p) => p.kind === 'official'));
  const own = $derived(library.packs.filter((p) => p.kind === 'remix'));
  const baseName = (p: PackSummary) =>
    library.packs.find((o) => o.kind === p.base?.kind && o.slug === p.base?.slug)?.name;

  let importFile = $state<File | null>(null);
  let catalogOpen = $state(false);
  let dragging = $state(false);

  function pick(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    importFile = input.files?.[0] ?? null;
    input.value = '';
  }

  function drop(e: DragEvent) {
    e.preventDefault();
    dragging = false;
    const f = e.dataTransfer?.files[0];
    if (f) importFile = f;
  }

  async function imported(p: PackSummary) {
    importFile = null;
    await refreshPacks();
    location.hash = href.pack(p);
  }

  function initials(name: string) {
    const words = name.split(/\s+/).filter(Boolean);
    return ((words[0]?.[0] ?? '') + (words[1]?.[0] ?? '')).toUpperCase() || '?';
  }
</script>

<main
  class:dragging
  ondragover={(e) => {
    e.preventDefault();
    dragging = true;
  }}
  ondragleave={(e) => {
    if (e.currentTarget === e.target) dragging = false;
  }}
  ondrop={drop}>
  <header>
    <div class="titles">
      <h1>Voice packs</h1>
      <p>Official packs stay as they are. Remix one to get your own version to change.</p>
    </div>
    <div class="header-actions">
      <label class="btn">
        <Icon name="upload" size={16} />Import .pkg file
        <input class="visually-hidden" type="file" accept=".pkg,.pck" onchange={pick} />
      </label>
      <button class="btn primary" onclick={() => (catalogOpen = true)}><Icon name="download" size={16} />Get official packs</button>
    </div>
  </header>

  {#if library.error}
    <p class="banner error" role="alert"><Icon name="alert" />{library.error}</p>
  {/if}

  {#if library.loaded && library.packs.length === 0 && !library.error}
    <section class="empty">
      <Icon name="speaker" size={32} />
      <h2>No voice packs yet</h2>
      <p>Start with an official pack in your language, then remix it with your own sounds.</p>
      <button class="btn primary" onclick={() => (catalogOpen = true)}><Icon name="download" size={16} />Get official packs</button>
      <p class="small">Or import a pack file such as <span class="mono">de.pkg</span>, or drop it here.</p>
    </section>
  {/if}

  {#if own.length > 0}
    <section>
      <h2>My packs</h2>
      <div class="cards">
        {#each own as p (p.slug)}
          <article class="card">
            <div class="card-head">
              <span class="avatar">{initials(p.name)}</span>
              <span class="card-titles">
                <strong>{p.name}</strong>
                <span>
                  {#if p.base}Remix of {baseName(p) ?? p.base.slug}{:else if p.source}Imported from {p.source}{:else}Your pack{/if}
                  · edited {relativeTime(p.updated)}
                </span>
              </span>
              <Menu label="More actions for {p.name}" items={packMenu(p)} />
            </div>
            <div class="progress-block">
              <div class="bar"><div style="width: {(100 * p.changedCount) / Math.max(1, p.soundCount)}%"></div></div>
              <span>{p.changedCount} of {p.soundCount} sounds changed</span>
            </div>
            <div class="card-actions">
              <a class="btn primary" href={href.pack(p)}>Open</a>
              <button class="btn" onclick={() => openInstall(p)}><Icon name="robot" size={16} />Install</button>
            </div>
          </article>
        {/each}
      </div>
    </section>
  {/if}

  {#if official.length > 0}
    <section>
      <div class="section-head">
        <h2>Official packs</h2>
        <button class="link" onclick={() => (catalogOpen = true)}>Get more official packs</button>
      </div>
      <div class="table-wrap">
        <table class="t">
          <thead>
            <tr>
              <th scope="col" style="width: 45%">Pack</th>
              <th scope="col" style="width: 15%">Sounds</th>
              <th scope="col" style="width: 40%" class="right"><span class="visually-hidden">Actions</span></th>
            </tr>
          </thead>
          <tbody>
            {#each official as p (p.slug)}
              <tr>
                <th scope="row">
                  <span class="cell-title">{p.name}</span>
                  <span class="mono">{p.language ? `${p.language} · ${languageName(p.language)}` : p.slug} · added {relativeTime(p.created)}</span>
                </th>
                <td>{p.soundCount}</td>
                <td class="right">
                  <span class="row-actions">
                    <a class="btn" href={href.pack(p)}>Browse</a>
                    <button class="btn primary" onclick={() => openPackDialog('remix', p)}>Remix</button>
                    <Menu label="More actions for {p.name}" items={packMenu(p)} />
                  </span>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </section>
  {/if}

  {#if library.dataDir}
    <p class="footnote">
      <Icon name="folder" size={16} />Everything is saved in <span class="mono">{library.dataDir}</span>
      <button class="link" onclick={() => api.revealLibrary().catch(toastError)}>Open folder</button>
    </p>
  {/if}
</main>

{#if catalogOpen}
  <CatalogDialog onclose={() => (catalogOpen = false)} />
{/if}

{#if importFile}
  {#key importFile}
    <ImportDialog file={importFile} onclose={() => (importFile = null)} onimported={imported} />
  {/key}
{/if}

<style>
  main {
    flex: 999 1 560px;
    min-width: 0;
    box-sizing: border-box;
    padding: 32px 40px;
    display: flex;
    flex-direction: column;
    gap: 28px;
    outline: 2px dashed transparent;
    outline-offset: -12px;
  }
  main.dragging {
    outline-color: var(--blue);
    background: var(--tint-2);
  }
  header {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    justify-content: space-between;
    gap: 16px;
  }
  .titles {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  h1 {
    font-size: 28px;
    letter-spacing: -0.01em;
  }
  .titles p {
    color: var(--muted);
    font-size: 14px;
  }
  h2 {
    font-size: 18px;
  }
  .header-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .section-head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
  }
  .section-head .link {
    font-size: 14px;
  }
  section {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .banner {
    display: flex;
    gap: 10px;
    align-items: center;
    padding: 14px 16px;
    border-radius: 12px;
    font-size: 14px;
  }
  .banner.error {
    background: #fdecea;
    color: var(--danger);
  }
  .empty {
    align-items: center;
    text-align: center;
    padding: 48px 24px;
    border: 1.5px dashed #9ec2f5;
    border-radius: 16px;
    background: var(--tint-2);
    color: var(--blue-dark);
  }
  .empty p {
    color: var(--text-2);
    font-size: 14px;
  }
  .empty p.small {
    font-size: 13px;
    color: var(--muted);
  }
  .cards {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
    gap: 16px;
  }
  .card {
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding: 18px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 16px;
  }
  .card-head {
    display: flex;
    gap: 12px;
    align-items: flex-start;
  }
  .avatar {
    width: 44px;
    height: 44px;
    flex: none;
    border-radius: 12px;
    background: var(--tint);
    color: var(--blue);
    display: flex;
    align-items: center;
    justify-content: center;
    font-weight: 700;
  }
  .card-titles {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 3px;
    font-size: 13px;
    color: var(--muted);
  }
  .card-titles strong {
    font-size: 16px;
    color: var(--text);
  }
  .progress-block {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 13px;
    color: var(--text-2);
  }
  .bar {
    height: 6px;
    border-radius: 3px;
    background: var(--border);
    overflow: hidden;
  }
  .bar div {
    height: 100%;
    background: var(--blue);
  }
  .card-actions {
    display: flex;
    gap: 8px;
  }
  .card-actions .btn {
    flex: 1;
  }
  .row-actions {
    display: inline-flex;
    gap: 8px;
    align-items: center;
  }
  .link {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    color: var(--blue-dark);
    text-decoration: underline;
    cursor: pointer;
  }
  .table-wrap {
    overflow-x: auto;
  }
  .t {
    width: 100%;
    min-width: 480px;
    border-collapse: separate;
    border-spacing: 0;
    overflow: clip;
    border: 1px solid var(--border);
    border-radius: 14px;
    background: var(--surface);
  }
  .t th,
  .t td {
    border-bottom: 1px solid var(--line);
    padding: 12px 16px;
    text-align: left;
    vertical-align: middle;
    font-size: 14px;
    color: var(--text-2);
  }
  .t thead th {
    font-size: 12px;
    font-weight: 600;
    color: var(--muted);
    text-transform: uppercase;
    letter-spacing: 0.04em;
    background: #f8fafd;
  }
  .t tbody tr:last-child > * {
    border-bottom: 0;
  }
  .t tbody th {
    font-weight: 400;
  }
  .cell-title {
    display: block;
    font-weight: 600;
    color: var(--text);
    margin-bottom: 2px;
  }
  .right {
    text-align: right !important;
  }
  .footnote {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    color: var(--muted);
  }
</style>
