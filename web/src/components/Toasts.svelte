<script lang="ts">
  import Icon from './Icon.svelte';
  import { dismissToast, toasts } from '../lib/state.svelte';
</script>

<div class="toasts" aria-live="polite">
  {#each toasts as t (t.id)}
    <div class="toast" class:error={t.kind === 'error'} role={t.kind === 'error' ? 'alert' : 'status'}>
      <span>{t.text}</span>
      <button aria-label="Dismiss" onclick={() => dismissToast(t.id)}><Icon name="close" size={16} /></button>
    </div>
  {/each}
</div>

<style>
  .toasts {
    position: fixed;
    left: 50%;
    bottom: 24px;
    transform: translateX(-50%);
    z-index: 50;
    display: flex;
    flex-direction: column;
    gap: 8px;
    width: min(520px, calc(100vw - 32px));
  }
  .toast {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 8px 8px 8px 18px;
    border-radius: 14px;
    background: var(--navy);
    color: #fff;
    font-size: 14px;
    box-shadow: 0 12px 32px rgba(5, 12, 24, 0.3);
  }
  .toast.error {
    background: var(--danger);
  }
  .toast span {
    flex: 1;
  }
  .toast button {
    width: 36px;
    height: 36px;
    border: 0;
    border-radius: 8px;
    background: transparent;
    color: inherit;
    display: flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
  }
  .toast button:hover {
    background: rgba(255, 255, 255, 0.12);
  }
</style>
