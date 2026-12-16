<script lang="ts">
  let {
    title,
    description = '',
    initial,
    submitLabel,
    onsubmit,
    onclose,
  }: {
    title: string;
    description?: string;
    initial: string;
    submitLabel: string;
    onsubmit: (name: string) => Promise<void>;
    onclose: () => void;
  } = $props();

  // svelte-ignore state_referenced_locally
  let name = $state(initial);
  let busy = $state(false);
  let error = $state('');
  let dialog: HTMLDialogElement;
  let input: HTMLInputElement;

  $effect(() => {
    dialog.showModal();
    input.select();
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      await onsubmit(name.trim());
      dialog.close();
    } catch (err) {
      error = (err as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<dialog class="modal" bind:this={dialog} {onclose} aria-labelledby="name-dialog-title">
  <form class="modal-body" onsubmit={submit}>
    <div class="modal-head">
      <h2 id="name-dialog-title">{title}</h2>
      {#if description}<p>{description}</p>{/if}
    </div>
    <label class="field">
      Name
      <input class="input" bind:this={input} bind:value={name} required maxlength="80" />
    </label>
    {#if error}<p class="form-error" role="alert">{error}</p>{/if}
    <div class="modal-actions">
      <button type="button" class="btn" onclick={() => dialog.close()}>Cancel</button>
      <button type="submit" class="btn primary" disabled={busy || !name.trim()}>{submitLabel}</button>
    </div>
  </form>
</dialog>
