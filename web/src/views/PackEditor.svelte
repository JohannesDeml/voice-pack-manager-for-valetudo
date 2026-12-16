<script lang="ts">
  import Icon from '../components/Icon.svelte';
  import Menu from '../components/Menu.svelte';
  import { api, type PackDetail, type PackRef } from '../lib/api';
  import { formatDuration, formatRate, languageName } from '../lib/format';
  import { openPackDialog, packMenu } from '../lib/packActions.svelte';
  import { href, library, player, stopPlayback, togglePlay } from '../lib/state.svelte';

  let { packRef }: { packRef: PackRef } = $props();

  let pack = $state<PackDetail | null>(null);
  let error = $state('');
  let query = $state('');
  let filter = $state('all'); // 'all', 'changed' or a category id

  $effect(() => {
    const ref = { kind: packRef.kind, slug: packRef.slug };
    pack = null;
    error = '';
    query = '';
    filter = 'all';
    api.getPack(ref).then(
      (p) => (pack = p),
      (e) => (error = e.status === 404 ? 'This pack does not exist (anymore).' : e.message),
    );
    return stopPlayback;
  });

  // The library list is refreshed after renames, so prefer its name.
  const summary = $derived(pack && (library.packs.find((p) => p.kind === pack!.kind && p.slug === pack!.slug) ?? pack));
  const name = $derived(summary?.name ?? '');

  const categoryTitle = $derived(new Map(pack?.categories.map((c) => [c.id, c.title]) ?? []));

  const chips = $derived.by(() => {
    if (!pack) return [];
    const out = [{ id: 'all', label: 'All', count: pack.sounds.length }];
    if (pack.kind === 'remix') {
      out.push({ id: 'changed', label: 'Changed', count: pack.sounds.filter((s) => s.status !== 'original').length });
    }
    for (const c of pack.categories) {
      const count = pack.sounds.filter((s) => s.category === c.id).length;
      if (count > 0) out.push({ id: c.id, label: c.title, count });
    }
    return out;
  });

  const shown = $derived.by(() => {
    if (!pack) return [];
    const q = query.trim().toLowerCase();
    return pack.sounds.filter(
      (s) =>
        (filter === 'all' || (filter === 'changed' ? s.status !== 'original' : s.category === filter)) &&
        (!q || s.title.toLowerCase().includes(q) || s.name.toLowerCase().includes(q)),
    );
  });

  const subtitle = $derived.by(() => {
    if (!pack) return '';
    if (pack.kind === 'official') {
      return `Official pack · ${pack.language ? languageName(pack.language) : pack.slug} · ${pack.soundCount} sounds`;
    }
    const base = pack.base && library.packs.find((p) => p.kind === pack!.base!.kind && p.slug === pack!.base!.slug);
    const origin = pack.base ? `Remix of ${base?.name ?? pack.base.slug}` : pack.source ? `Imported from ${pack.source}` : 'Your pack';
    return `${origin} · ${pack.changedCount} of ${pack.soundCount} sounds changed`;
  });

  const STATUS_LABEL = { original: 'Original', replaced: 'Replaced', recorded: 'Recorded' } as const;
</script>

<main>
  <header>
    <div class="titles">
      <nav aria-label="Breadcrumb" class="crumbs"><a href={href.library}>Voice packs</a> <span aria-hidden="true">/</span> {name}</nav>
      <h1>
        {name || (error ? 'Pack not found' : 'Loading…')}
        {#if summary?.kind === 'remix'}
          <button class="icon-btn" aria-label="Rename {name}" title="Rename" onclick={() => openPackDialog('rename', summary)}>
            <Icon name="pencil" size={16} />
          </button>
        {/if}
      </h1>
      {#if pack}<p>{subtitle}</p>{/if}
    </div>
    {#if summary}
      <div class="actions">
        <label class="search">
          <Icon name="search" size={16} />
          <input type="search" placeholder="Search sounds" aria-label="Search sounds" bind:value={query} />
        </label>
        {#if summary.kind === 'official'}
          <button class="btn primary" onclick={() => openPackDialog('remix', summary)}><Icon name="copy" size={16} />Remix this pack</button>
        {:else}
          <a class="btn" href={api.exportUrl(summary)} download><Icon name="download" size={16} />Export .pkg</a>
        {/if}
        <Menu label="More actions for {name}" items={packMenu(summary)} />
      </div>
    {/if}
  </header>

  {#if error}
    <p class="banner error" role="alert"><Icon name="alert" />{error} <a href={href.library}>Back to all packs</a></p>
  {/if}

  {#if pack}
    {#if pack.kind === 'official'}
      <p class="banner info">Official packs stay unchanged, so you can always go back to them. Your changes go into a remix of this pack.</p>
    {/if}

    <div class="chips" role="group" aria-label="Filter sounds">
      {#each chips as c (c.id)}
        <button class="chip-btn" class:active={filter === c.id} aria-pressed={filter === c.id} onclick={() => (filter = c.id)}>
          {c.label} <span>{c.count}</span>
        </button>
      {/each}
    </div>

    <div class="table-wrap">
      <table class="t">
        <thead>
          <tr>
            <th scope="col" style="width: 8%"><span class="visually-hidden">Play</span></th>
            <th scope="col" style="width: 44%">Sound</th>
            <th scope="col" style="width: 22%">Category</th>
            <th scope="col" style="width: 12%">Length</th>
            <th scope="col" style="width: 14%">Status</th>
          </tr>
        </thead>
        <tbody>
          {#each shown as s (s.name)}
            {@const url = api.soundUrl(pack, s.name)}
            {@const active = player.src === url}
            {@const playing = active && player.playing}
            <tr class:active>
              <td>
                <button class="play" class:playing aria-label="{playing ? 'Pause' : 'Play'} {s.title}" onclick={() => togglePlay(url)}>
                  <Icon name={playing ? 'pause' : 'play'} size={14} />
                </button>
              </td>
              <th scope="row">
                <span class="cell-title">{s.title}</span>
                {#if active}
                  <span class="progress">
                    <span class="track"><span style="width: {(100 * player.time) / (player.duration || s.duration || 1)}%"></span></span>
                    <span class="mono">{player.time.toFixed(1)} / {s.duration.toFixed(1)} s</span>
                  </span>
                {:else}
                  <span class="mono">{s.name} · {formatRate(s.sampleRate)}</span>
                {/if}
              </th>
              <td>{categoryTitle.get(s.category) ?? s.category}</td>
              <td>{formatDuration(s.duration)}</td>
              <td>
                {#if s.formatError}
                  <span class="chip warning" title={s.formatError}>Unreadable</span>
                {:else}
                  <span class="chip {s.status}">{STATUS_LABEL[s.status]}</span>
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="5" class="none">No sounds match “{query}”.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
    <p class="footnote">Showing {shown.length} of {pack.sounds.length} sounds.</p>
  {/if}
</main>

<style>
  main {
    flex: 999 1 560px;
    min-width: 0;
    box-sizing: border-box;
    padding: 32px 40px;
    display: flex;
    flex-direction: column;
    gap: 20px;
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
    min-width: 0;
  }
  .crumbs {
    font-size: 13px;
    color: var(--muted);
  }
  .crumbs a {
    text-decoration: none;
  }
  h1 {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 28px;
    letter-spacing: -0.01em;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
  }
  .titles p {
    color: var(--muted);
    font-size: 14px;
  }
  .search {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 44px;
    padding: 0 14px;
    border: 1px solid var(--border-2);
    border-radius: var(--radius);
    background: var(--surface);
    color: var(--muted);
  }
  .search:focus-within {
    border-color: var(--blue);
    box-shadow: 0 0 0 3px var(--tint);
  }
  .search input {
    border: 0;
    outline: 0;
    font: inherit;
    font-size: 14px;
    width: 200px;
    background: transparent;
    color: var(--text);
  }
  .banner {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    align-items: center;
    padding: 14px 18px;
    border-radius: 12px;
    font-size: 14px;
  }
  .banner.error {
    background: #fdecea;
    color: var(--danger);
  }
  .banner.info {
    background: var(--tint-2);
    border: 1.5px dashed #9ec2f5;
    color: var(--blue-dark);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .chip-btn {
    height: 36px;
    padding: 0 14px;
    border-radius: 999px;
    border: 1px solid var(--border-2);
    background: var(--surface);
    color: var(--text-2);
    font: inherit;
    font-size: 13px;
    cursor: pointer;
  }
  .chip-btn span {
    color: var(--muted);
    margin-left: 2px;
  }
  .chip-btn.active {
    border-color: var(--navy);
    background: var(--navy);
    color: #fff;
    font-weight: 600;
  }
  .chip-btn.active span {
    color: #b9c7da;
  }
  .table-wrap {
    overflow-x: auto;
  }
  .t {
    width: 100%;
    min-width: 640px;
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
    padding: 10px 14px;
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
  .t tbody tr.active > * {
    background: var(--tint-row);
  }
  .cell-title {
    display: block;
    font-weight: 600;
    color: var(--text);
    margin-bottom: 3px;
  }
  .play {
    width: 40px;
    height: 40px;
    border-radius: 50%;
    border: 0;
    background: var(--tint);
    color: var(--blue);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
  }
  .play:hover,
  .play.playing {
    background: var(--blue);
    color: #fff;
  }
  .progress {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .track {
    flex: 1;
    max-width: 220px;
    height: 4px;
    border-radius: 2px;
    background: #d6e4f7;
    overflow: hidden;
  }
  .track span {
    display: block;
    height: 100%;
    background: var(--blue);
  }
  .none {
    text-align: center !important;
    color: var(--muted);
    padding: 32px !important;
  }
  .footnote {
    font-size: 13px;
    color: var(--muted);
  }
</style>
