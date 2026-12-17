<script lang="ts">
  import Icon from '../components/Icon.svelte';
  import Menu from '../components/Menu.svelte';
  import RecordDialog from '../components/RecordDialog.svelte';
  import { api, type PackDetail, type PackRef, type Sound } from '../lib/api';
  import { formatDuration, formatRate, languageName } from '../lib/format';
  import { openPackDialog, packMenu } from '../lib/packActions.svelte';
  import { openInstall } from '../lib/robot.svelte';
  import type { Bounds } from '../lib/audio/dsp';
  import type { Clip } from '../lib/audio/process';
  import { type DragCheck, checkDraggedTypes, matchFiles, replaceSound } from '../lib/replace';
  import { href, library, player, refreshPacks, stopPlayback, toast, toastError, togglePlay } from '../lib/state.svelte';

  let { packRef }: { packRef: PackRef } = $props();

  let pack = $state<PackDetail | null>(null);
  let error = $state('');
  let query = $state('');
  let filter = $state('all'); // 'all', 'changed' or a category id
  let busy = $state<Record<string, boolean>>({});
  let dropTarget = $state<string | null>(null); // sound name, or '' for the whole page
  let dropCheck = $state<DragCheck>('unknown'); // what the dragged files look like
  let dropMany = $state(false); // several files dragged onto one sound
  let fileInput = $state<HTMLInputElement>();
  let filesInput = $state<HTMLInputElement>();
  let fileTarget: Sound | null = null;
  let recordTarget = $state<Sound | null>(null);

  $effect(() => {
    const ref = { kind: packRef.kind, slug: packRef.slug };
    pack = null;
    error = '';
    query = '';
    filter = 'all';
    busy = {};
    recordTarget = null;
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

  const editable = $derived(pack?.kind === 'remix');

  function applySound(updated: Sound) {
    if (!pack) return;
    const i = pack.sounds.findIndex((s) => s.name === updated.name);
    if (i >= 0) pack.sounds[i] = updated;
    pack.changedCount = pack.sounds.filter((s) => s.status !== 'original').length;
  }

  /** Runs a change to one sound, with the row marked busy. Returns whether it worked. */
  async function change(sound: Sound, task: () => Promise<Sound>): Promise<boolean> {
    if (!pack || busy[sound.name]) return false;
    if (player.src.startsWith(api.soundUrl(pack, sound.name))) stopPlayback();
    busy[sound.name] = true;
    try {
      applySound(await task());
      return true;
    } catch (e) {
      toastError(e instanceof Error ? new Error(`${sound.title}: ${e.message}`) : e);
      return false;
    } finally {
      delete busy[sound.name];
    }
  }

  async function replaceFromFile(sound: Sound, file: File) {
    const p = pack!;
    if (await change(sound, () => replaceSound(p, sound, file, 'replaced'))) {
      toast(`Replaced “${sound.title}” with ${file.name}`);
      refreshPacks();
    }
  }

  async function revert(sound: Sound) {
    const p = pack!;
    if (await change(sound, () => api.revertSound(p, sound.name))) {
      toast(`“${sound.title}” is the original again`);
      refreshPacks();
    }
  }

  /** What the record dialog plays as "the original". */
  function originalUrl(sound: Sound): string {
    const p = pack!;
    const baseExists = p.base && library.packs.some((x) => x.kind === p.base!.kind && x.slug === p.base!.slug);
    return baseExists ? api.soundUrl(p.base!, sound.name) : api.soundUrl(p, sound.name, sound.version);
  }

  async function saveRecording(sound: Sound, clip: Clip, trim: Bounds) {
    const p = pack!;
    busy[sound.name] = true;
    try {
      applySound(await replaceSound(p, sound, clip, 'recorded', trim));
    } finally {
      delete busy[sound.name];
    }
    toast(`Saved your recording of “${sound.title}”`);
    refreshPacks();
  }

  function chooseFile(sound: Sound) {
    fileTarget = sound;
    fileInput?.click();
  }

  function onFileChosen() {
    const file = fileInput?.files?.[0];
    if (file && fileTarget) replaceFromFile(fileTarget, file);
    if (fileInput) fileInput.value = '';
    fileTarget = null;
  }

  // Drag and drop: onto a row replaces that sound; onto the page, files are
  // matched to sounds by name (e.g. no_power.mp3 replaces no_power.wav).
  const hasFiles = (e: DragEvent) => e.dataTransfer?.types.includes('Files') ?? false;

  function onDragOver(e: DragEvent, sound?: Sound) {
    if (!hasFiles(e)) return;
    e.preventDefault(); // also keeps the browser from opening the file
    if (sound) e.stopPropagation(); // or the page's handler takes over again
    const onRow = !!sound && !busy[sound.name];
    // Only the types are known before the drop, and not in every browser.
    const types = Array.from(e.dataTransfer?.items ?? [])
      .filter((i) => i.kind === 'file')
      .map((i) => i.type);
    dropCheck = checkDraggedTypes(types, onRow);
    dropMany = onRow && types.length > 1;
    if (e.dataTransfer) e.dataTransfer.dropEffect = editable && dropCheck !== 'bad' ? 'copy' : 'none';
    if (editable) dropTarget = onRow ? sound.name : '';
  }

  function onDragLeave(e: DragEvent) {
    // Only when the pointer leaves the window, not when moving between rows.
    if (!e.relatedTarget) dropTarget = null;
  }

  async function onDrop(e: DragEvent, sound?: Sound) {
    if (!hasFiles(e)) return;
    e.preventDefault();
    e.stopPropagation();
    dropTarget = null;
    const files = Array.from(e.dataTransfer?.files ?? []);
    if (!pack || files.length === 0) return;
    if (!editable) {
      toast('Official packs stay unchanged. Remix this pack to replace sounds.');
      return;
    }
    if (sound && !busy[sound.name]) {
      if (files.length > 1) toast(`Used ${files[0].name} only: drop one file on a sound.`);
      await replaceFromFile(sound, files[0]);
      return;
    }
    await replaceMatching(files);
  }

  function onFilesChosen() {
    const files = Array.from(filesInput?.files ?? []);
    if (filesInput) filesInput.value = '';
    if (files.length) replaceMatching(files);
  }

  /** Replaces the sounds named like the files (no_power.mp3 → no_power.wav). */
  async function replaceMatching(files: File[]) {
    if (!pack) return;
    const { matched, unmatched } = matchFiles(files, pack.sounds);
    if (matched.length === 0) {
      toast('No file matches a sound name. Drop a file on a sound to replace it, or name it like the sound (e.g. no_power.mp3).', 'error');
      return;
    }
    const p = pack;
    let ok = 0;
    for (const [file, s] of matched) {
      if (await change(s, () => replaceSound(p, s, file, 'replaced'))) ok++;
    }
    refreshPacks();
    let msg = `Replaced ${ok} of ${matched.length} ${matched.length === 1 ? 'sound' : 'sounds'}`;
    if (unmatched.length) msg += `. No sound matches ${unmatched.map((f) => f.name).join(', ')}`;
    toast(msg, ok === matched.length && !unmatched.length ? 'info' : 'error');
  }

  const STATUS_LABEL = { original: 'Original', replaced: 'Replaced', recorded: 'Recorded' } as const;
</script>

<main
  ondragover={(e) => onDragOver(e)}
  ondragleave={onDragLeave}
  ondrop={(e) => onDrop(e)}>
  <header>
    <div class="titles">
      <nav aria-label="Breadcrumb" class="crumbs"><a href={href.library}>Voice packs</a> <span aria-hidden="true">/</span> {name}</nav>
      <h1>
        {name || (error ? 'Pack not found' : 'Loading…')}
        {#if summary?.kind === 'remix'}
          <button class="btn icon-btn ghost small" aria-label="Rename {name}" title="Rename" onclick={() => openPackDialog('rename', summary)}>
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
          <button class="btn" onclick={() => openInstall(summary)}><Icon name="robot" size={16} />Install on robot</button>
          <button class="btn primary" onclick={() => openPackDialog('remix', summary)}><Icon name="copy" size={16} />Remix this pack</button>
        {:else}
          <a class="btn" href={api.exportUrl(summary)} download><Icon name="download" size={16} />Export .pkg</a>
          <button class="btn primary" onclick={() => openInstall(summary)}><Icon name="robot" size={16} />Install on robot</button>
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
    {:else}
      <input type="file" accept="audio/*" class="visually-hidden" tabindex="-1" aria-hidden="true" bind:this={fileInput} onchange={onFileChosen} />
      <input type="file" accept="audio/*" multiple class="visually-hidden" tabindex="-1" aria-hidden="true" bind:this={filesInput} onchange={onFilesChosen} />
    {/if}

    <div class="chips" role="group" aria-label="Filter sounds">
      {#each chips as c (c.id)}
        <button class="chip-btn" class:active={filter === c.id} aria-pressed={filter === c.id} onclick={() => (filter = c.id)}>
          {c.label} <span>{c.count}</span>
        </button>
      {/each}
    </div>

    <div class="card">
      <div class="table-wrap">
        <table class="t">
          <thead>
            <tr>
              <th scope="col" style="width: 64px"><span class="visually-hidden">Play</span></th>
              <th scope="col">Sound</th>
              <th scope="col">Category</th>
              <th scope="col">Length</th>
              <th scope="col">Status</th>
              {#if editable}<th scope="col" class="right">Actions</th>{/if}
            </tr>
          </thead>
          <tbody>
            {#each shown as s (s.name)}
              {@const url = api.soundUrl(pack, s.name, s.version)}
              {@const active = player.src === url}
              {@const playing = active && player.playing}
              {@const over = dropTarget === s.name}
              <tr
                class:active
                class:drop={over}
                class:drop-bad={over && dropCheck === 'bad'}
                ondragover={(e) => onDragOver(e, s)}
                ondrop={(e) => onDrop(e, s)}>
                <td>
                  <button class="play" class:playing aria-label="{playing ? 'Pause' : 'Play'} {s.title}" onclick={() => togglePlay(url)}>
                    <Icon name={playing ? 'pause' : 'play'} size={14} />
                  </button>
                </td>
                <th scope="row">
                  <span class="cell-title">{s.title}</span>
                  {#if over}
                    <span class="drop-hint">
                      {#if dropCheck === 'bad'}
                        <Icon name="close" size={14} />Not an audio file
                      {:else}
                        <Icon name="upload" size={14} />Drop to replace this sound{dropMany ? ' (only the first file is used)' : ''}
                      {/if}
                    </span>
                  {:else if active}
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
                  {#if busy[s.name]}
                    <span class="chip working"><span class="spinner" aria-hidden="true"></span>Working…</span>
                  {:else if s.formatError}
                    <span class="chip warning" title={s.formatError}>Unreadable</span>
                  {:else}
                    <span class="chip {s.status}">{STATUS_LABEL[s.status]}</span>
                  {/if}
                </td>
                {#if editable}
                  <td class="right">
                    <span class="row-actions">
                      <button class="btn icon-btn ghost small" disabled={busy[s.name]} title="Record" aria-label="Record {s.title}" onclick={() => (recordTarget = s)}>
                        <Icon name="mic" size={16} />
                      </button>
                      <button class="btn icon-btn ghost small" disabled={busy[s.name]} title="Replace with a file" aria-label="Replace {s.title} with a file" onclick={() => chooseFile(s)}>
                        <Icon name="upload" size={16} />
                      </button>
                      <button class="btn icon-btn ghost small" disabled={busy[s.name] || s.status === 'original'} title="Revert to the original" aria-label="Revert {s.title} to the original" onclick={() => revert(s)}>
                        <Icon name="undo" size={16} />
                      </button>
                    </span>
                  </td>
                {/if}
              </tr>
            {:else}
              <tr><td colspan={editable ? 6 : 5} class="none">No sounds match “{query}”.</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if editable}
        {@const over = dropTarget === ''}
        <div class="dropzone-wrap" class:over>
          <div class="dropzone" class:over class:bad={over && dropCheck === 'bad'}>
            <Icon name={over && dropCheck === 'bad' ? 'close' : 'plus'} size={20} />
            <span>
              {#if over && dropCheck === 'bad'}
                These are not audio files
              {:else if over}
                Drop to replace the sounds with the same names
              {:else}
                Drop audio files named like the sounds (e.g. <span class="mono">no_power.mp3</span>) or
                <button class="link" onclick={() => filesInput?.click()}>browse</button>
              {/if}
            </span>
          </div>
        </div>
      {/if}
    </div>
    <p class="footnote">
      Showing {shown.length} of {pack.sounds.length} sounds.
      {#if editable}To replace a single sound, drop a file on its row.{/if}
    </p>
  {/if}
</main>

{#if pack && recordTarget}
  {@const s = recordTarget}
  <RecordDialog
    title={s.title}
    soundName={s.name}
    sampleRate={s.sampleRate}
    originalUrl={originalUrl(s)}
    onsave={(clip, trim) => saveRecording(s, clip, trim)}
    onclose={() => (recordTarget = null)} />
{/if}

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
  .card {
    overflow: clip;
    border: 1px solid var(--border);
    border-radius: 14px;
    background: var(--surface);
  }
  .table-wrap {
    overflow-x: auto;
  }
  .t {
    width: 100%;
    min-width: 640px;
    border-collapse: separate;
    border-spacing: 0;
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
  /* A row files are dragged onto: tinted, with an outline around the row. */
  .t tbody tr.drop {
    --drop: var(--blue);
    --drop-bg: var(--tint);
  }
  .t tbody tr.drop-bad {
    --drop: var(--danger);
    --drop-bg: #fdecea;
  }
  .t tbody tr.drop > * {
    background: var(--drop-bg);
    box-shadow:
      inset 0 2px 0 var(--drop),
      inset 0 -2px 0 var(--drop);
  }
  .t tbody tr.drop > :first-child {
    border-radius: 10px 0 0 10px;
    box-shadow:
      inset 2px 0 0 var(--drop),
      inset 0 2px 0 var(--drop),
      inset 0 -2px 0 var(--drop);
  }
  .t tbody tr.drop > :last-child {
    border-radius: 0 10px 10px 0;
    box-shadow:
      inset -2px 0 0 var(--drop),
      inset 0 2px 0 var(--drop),
      inset 0 -2px 0 var(--drop);
  }
  .drop-hint {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 13px;
    font-weight: 600;
    color: var(--drop);
  }
  .dropzone-wrap {
    padding: 16px;
    border-top: 1px solid var(--line);
    background: var(--surface);
  }
  /* While files are dragged over the page, keep the drop area in view. */
  .dropzone-wrap.over {
    position: sticky;
    bottom: 0;
    z-index: 1;
  }
  .dropzone {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 10px;
    min-height: 76px;
    padding: 12px 20px;
    border: 2px dashed #cdd6e2;
    border-radius: 12px;
    color: var(--muted);
    font-size: 15px;
    text-align: center;
    transition:
      background 0.12s,
      border-color 0.12s,
      color 0.12s;
  }
  .dropzone :global(svg) {
    flex: none;
  }
  .dropzone .mono {
    color: var(--text);
    font-size: 14px;
  }
  .dropzone.over {
    border-color: var(--blue);
    background: var(--tint);
    color: var(--blue-dark);
    font-weight: 600;
  }
  .dropzone.bad {
    border-color: var(--danger);
    background: #fdecea;
    color: var(--danger);
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    font-weight: 700;
    color: var(--blue);
    cursor: pointer;
  }
  .link:hover {
    text-decoration: underline;
  }
  .right {
    text-align: right !important;
  }
  .row-actions {
    display: inline-flex;
    gap: 4px;
  }
  .chip.working {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    background: var(--tint);
    color: var(--blue-dark);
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
