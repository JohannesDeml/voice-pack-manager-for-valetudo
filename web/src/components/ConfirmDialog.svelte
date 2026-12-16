<script lang="ts">
  let {
    title,
    message,
    confirmLabel,
    onconfirm,
    onclose,
  }: {
    title: string;
    message: string;
    confirmLabel: string;
    onconfirm: () => Promise<void>;
    onclose: () => void;
  } = $props();

  let busy = $state(false);
  let error = $state('');
  let dialog: HTMLDialogElement;

  $effect(() => {
    dialog.showModal();
  });

  async function confirm() {
    busy = true;
    error = '';
    try {
      await onconfirm();
      dialog.close();
    } catch (err) {
      error = (err as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<dialog class="modal" bind:this={dialog} {onclose} aria-labelledby="confirm-title" aria-describedby="confirm-message">
  <div class="modal-body">
    <div class="modal-head">
      <h2 id="confirm-title">{title}</h2>
      <p id="confirm-message">{message}</p>
    </div>
    {#if error}<p class="form-error" role="alert">{error}</p>{/if}
    <div class="modal-actions">
      <!-- svelte-ignore a11y_autofocus -->
      <button type="button" class="btn" autofocus onclick={() => dialog.close()}>Cancel</button>
      <button type="button" class="btn danger" disabled={busy} onclick={confirm}>{confirmLabel}</button>
    </div>
  </div>
</dialog>
