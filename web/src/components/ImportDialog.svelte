<script lang="ts">
  import { api, type PackSummary } from '../lib/api';
  import { guessImport } from '../lib/format';

  let {
    file,
    onclose,
    onimported,
  }: {
    file: File;
    onclose: () => void;
    onimported: (p: PackSummary) => void;
  } = $props();

  const languagePattern = '[a-zA-Z]{2,3}(-[a-zA-Z0-9]{2,8})?';
  // The dialog is created per file, so reading the first value is intended.
  // svelte-ignore state_referenced_locally
  const guess = guessImport(file.name);
  let kind = $state<'official' | 'remix'>(guess.language ? 'official' : 'remix');
  let language = $state(guess.language);
  let name = $state(guess.name);
  let busy = $state(false);
  let error = $state('');
  let dialog: HTMLDialogElement;

  $effect(() => {
    dialog.showModal();
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      const pack =
        kind === 'official'
          ? await api.importPack(file, { kind, language: language.trim().toLowerCase(), name, source: file.name })
          : await api.importPack(file, { kind, name: name.trim(), source: file.name });
      onimported(pack);
    } catch (err) {
      error = (err as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<dialog bind:this={dialog} onclose={onclose} aria-labelledby="import-title">
  <form onsubmit={submit}>
    <div class="head">
      <h2 id="import-title">Import “{file.name}”</h2>
      <p>What kind of pack is this?</p>
    </div>

    <label class="option" class:selected={kind === 'official'}>
      <input type="radio" bind:group={kind} value="official" />
      <span class="option-body">
        <strong>Official Roborock pack</strong>
        <span>Kept unchanged. You remix it to make your own version.</span>
        {#if kind === 'official'}
          <span class="field">
            <span class="field-label">Language code</span>
            <input class="input" bind:value={language} required pattern={languagePattern} placeholder="de" size="6" />
          </span>
        {/if}
      </span>
    </label>

    <label class="option" class:selected={kind === 'remix'}>
      <input type="radio" bind:group={kind} value="remix" />
      <span class="option-body">
        <strong>Custom pack</strong>
        <span>A pack someone made. It becomes one of your packs, ready to change.</span>
        {#if kind === 'remix'}
          <span class="field">
            <span class="field-label">Name</span>
            <input class="input" bind:value={name} required maxlength="80" />
          </span>
        {/if}
      </span>
    </label>

    {#if error}
      <p class="error" role="alert">{error}</p>
    {/if}

    <div class="actions">
      <button type="button" class="btn" onclick={() => dialog.close()}>Cancel</button>
      <button type="submit" class="btn primary" disabled={busy}>{busy ? 'Importing…' : 'Import'}</button>
    </div>
  </form>
</dialog>

<style>
  dialog {
    width: min(460px, calc(100vw - 32px));
    padding: 0;
    border: 0;
    border-radius: 20px;
    box-shadow: 0 24px 60px rgba(5, 12, 24, 0.35);
  }
  dialog::backdrop {
    background: rgba(14, 27, 44, 0.5);
  }
  form {
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding: 24px;
  }
  .head {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin-bottom: 4px;
  }
  h2 {
    font-size: 19px;
    overflow-wrap: anywhere;
  }
  .head p {
    font-size: 14px;
    color: var(--muted);
  }
  .option {
    display: flex;
    gap: 12px;
    padding: 14px;
    border: 1.5px solid var(--border-2);
    border-radius: 14px;
    cursor: pointer;
  }
  .option.selected {
    border-color: var(--blue);
    background: var(--tint-2);
  }
  .option input[type='radio'] {
    width: 18px;
    height: 18px;
    margin: 2px 0 0;
    accent-color: var(--blue);
  }
  .option-body {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 13px;
    color: var(--muted);
  }
  .option-body strong {
    font-size: 15px;
    color: var(--text);
  }
  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-top: 8px;
  }
  .field-label {
    font-size: 13px;
    font-weight: 600;
    color: var(--text-2);
  }
  .error {
    color: var(--danger);
    font-size: 14px;
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 4px;
  }
</style>
