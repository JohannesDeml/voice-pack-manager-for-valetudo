<script lang="ts">
  // Lists the official packs of the Roborock app, to download into the
  // library (or update), with a preview sound for each.
  import Icon from './Icon.svelte';
  import { api, type Catalog, type CatalogEntry, type PackSummary } from '../lib/api';
  import { relativeTime } from '../lib/format';
  import { href, player, refreshPacks, stopPlayback, toast, togglePlay } from '../lib/state.svelte';

  let { onclose }: { onclose: () => void } = $props();

  let dialog: HTMLDialogElement;
  let catalog = $state<Catalog | null>(null);
  let error = $state('');
  let loading = $state(false);
  let busy = $state<Record<number, boolean>>({});

  async function load(refresh = false) {
    loading = true;
    error = '';
    try {
      catalog = await api.catalog(refresh);
    } catch (e) {
      error = (e as Error).message;
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    dialog.showModal();
    load();
    return stopPlayback;
  });

  const languages = $derived(catalog?.entries.filter((e) => e.language) ?? []);
  const special = $derived(catalog?.entries.filter((e) => !e.language) ?? []);

  async function download(e: CatalogEntry) {
    busy[e.id] = true;
    try {
      const p: PackSummary = await api.downloadCatalogPack(e.id);
      await refreshPacks();
      toast(e.updateAvailable ? `Updated “${p.name}”` : `Downloaded “${p.name}”`);
      catalog = await api.catalog();
    } catch (err) {
      toast(`${e.name}: ${(err as Error).message}`, 'error');
    } finally {
      delete busy[e.id];
    }
  }

  function open(e: CatalogEntry) {
    if (!e.pack) return;
    location.hash = href.pack(e.pack);
    dialog.close();
  }
</script>

{#snippet row(e: CatalogEntry)}
  {@const url = api.catalogPreviewUrl(e.id, e.version)}
  {@const playing = player.src === url && player.playing}
  <li>
    {#if e.previewable}
      <button class="play" class:playing aria-label="{playing ? 'Stop' : 'Listen to'} {e.name}" onclick={() => togglePlay(url)}>
        <Icon name={playing ? 'pause' : 'play'} size={14} />
      </button>
    {:else}
      <span class="play-placeholder"></span>
    {/if}
    <span class="titles">
      <strong>{e.name}</strong>
      <span lang={e.language}>{e.title}{e.subtitle && e.subtitle !== e.title ? ` · ${e.subtitle}` : ''}</span>
    </span>
    <span class="action">
      {#if !e.downloadable}
        <span class="note">Built into the robot</span>
      {:else if busy[e.id]}
        <span class="note"><span class="spinner" aria-hidden="true"></span>Downloading…</span>
      {:else if e.updateAvailable}
        <button class="btn primary small" onclick={() => download(e)}><Icon name="download" size={16} />Update</button>
      {:else if e.pack}
        <button class="btn small" onclick={() => open(e)}><Icon name="check" size={16} />In library</button>
      {:else}
        <button class="btn small" onclick={() => download(e)}><Icon name="download" size={16} />Download</button>
      {/if}
    </span>
  </li>
{/snippet}

<dialog class="modal catalog" bind:this={dialog} {onclose} aria-labelledby="catalog-title">
  <div class="modal-body">
    <div class="modal-head">
      <h2 id="catalog-title">Official voice packs</h2>
      <p>The voices of the Roborock app. Downloaded packs stay unchanged in your library; remix one to make your own.</p>
    </div>

    {#if catalog?.offline}
      <p class="banner" role="status">
        <Icon name="alert" />
        <span>Can't reach the server of official packs right now, so this is the list from {relativeTime(catalog.fetched)}.
          <button class="link" onclick={() => load(true)}>Try again</button></span>
      </p>
    {/if}

    {#if error}
      <p class="form-error" role="alert">{error} <button class="link" onclick={() => load(true)}>Try again</button></p>
    {:else if !catalog}
      <p class="loading"><span class="spinner" aria-hidden="true"></span>Loading the list of official packs…</p>
    {:else}
      <div class="lists">
        <section>
          <h3>Languages</h3>
          <ul>
            {#each languages as e (e.id)}{@render row(e)}{/each}
          </ul>
        </section>
        {#if special.length}
          <section>
            <h3>Special voices</h3>
            <ul>
              {#each special as e (e.id)}{@render row(e)}{/each}
            </ul>
          </section>
        {/if}
      </div>
    {/if}

    <div class="modal-actions">
      <button class="btn" disabled={loading} onclick={() => load(true)}>Refresh</button>
      <button class="btn primary" onclick={() => dialog.close()}>Done</button>
    </div>
  </div>
</dialog>

<style>
  dialog.catalog {
    width: min(620px, calc(100vw - 32px));
  }
  .lists {
    max-height: min(60vh, 560px);
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 18px;
    margin: 0 -8px;
    padding: 0 8px;
  }
  h3 {
    margin: 0 0 6px;
    font-size: 12px;
    font-weight: 600;
    color: var(--muted);
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 14px;
  }
  li {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 12px;
    border-bottom: 1px solid var(--line);
  }
  li:last-child {
    border-bottom: 0;
  }
  .play,
  .play-placeholder {
    width: 36px;
    height: 36px;
    flex: none;
  }
  .play {
    border-radius: 50%;
    border: 1px solid var(--border-2);
    background: var(--surface);
    color: var(--blue);
    display: flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
  }
  .play:hover,
  .play.playing {
    background: var(--blue);
    border-color: var(--blue);
    color: #fff;
  }
  .titles {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
    font-size: 13px;
    color: var(--muted);
  }
  .titles strong {
    font-size: 15px;
    color: var(--text);
  }
  .titles span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .action {
    flex: none;
  }
  .btn.small {
    height: 36px;
    padding: 0 12px;
  }
  .note {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    color: var(--muted);
  }
  .banner {
    display: flex;
    gap: 10px;
    align-items: flex-start;
    padding: 12px 14px;
    border-radius: 12px;
    background: #fdf0e1;
    color: #8a4b0b;
    font-size: 14px;
    line-height: 1.5;
  }
  .loading {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 24px 0;
    color: var(--muted);
    font-size: 14px;
  }
  .link {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    color: inherit;
    text-decoration: underline;
    cursor: pointer;
  }
</style>
