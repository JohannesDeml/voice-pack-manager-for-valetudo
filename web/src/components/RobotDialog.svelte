<script lang="ts">
  // Robot settings: where Valetudo runs, and a quick test.
  import Icon from './Icon.svelte';
  import RobotForm from './RobotForm.svelte';
  import { api, type RobotStatus } from '../lib/api';
  import { toastError } from '../lib/state.svelte';

  let { onclose }: { onclose: () => void } = $props();

  let dialog: HTMLDialogElement;
  let status = $state<RobotStatus | null>(null);
  let locating = $state(false);

  $effect(() => {
    dialog.showModal();
  });

  async function locate() {
    locating = true;
    try {
      await api.locateRobot();
    } catch (e) {
      toastError(e);
    } finally {
      locating = false;
    }
  }
</script>

<dialog class="modal" bind:this={dialog} {onclose} aria-labelledby="robot-title">
  <div class="modal-body">
    <div class="modal-head">
      <h2 id="robot-title">Your robot</h2>
      <p>Voice packs are installed through Valetudo on your robot.</p>
    </div>
    {#if status}
      <div class="success" role="status">
        <Icon name="check" />
        <span>
          <strong>Connected to {status.name}</strong>{status.valetudoVersion ? ` (Valetudo ${status.valetudoVersion})` : ''}.
          {#if !status.voicePacks}<br />This robot can't install voice packs through Valetudo.{/if}
        </span>
      </div>
      <div class="modal-actions">
        <button class="btn" onclick={() => (status = null)}>Change</button>
        {#if status.canLocate}
          <button class="btn" disabled={locating} onclick={locate}><Icon name="speaker" size={16} />Let the robot speak</button>
        {/if}
        <button class="btn primary" onclick={() => dialog.close()}>Done</button>
      </div>
    {:else}
      <RobotForm submitLabel="Connect and save" onconnected={(s) => (status = s)} oncancel={() => dialog.close()} />
    {/if}
  </div>
</dialog>

<style>
  .success {
    display: flex;
    gap: 10px;
    align-items: flex-start;
    padding: 12px 14px;
    border-radius: 12px;
    background: #e6f6ee;
    color: #11643f;
    font-size: 14px;
    line-height: 1.5;
  }
</style>
