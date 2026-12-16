<script lang="ts">
  // Covers the app once it was quit or stopped responding.
  import Icon from './Icon.svelte';
  import { app } from '../lib/lifecycle.svelte';
</script>

<div class="closed" role="alertdialog" aria-labelledby="closed-title" aria-describedby="closed-text">
  <div class="box">
    <span class="logo"><Icon name="speaker" size={28} /></span>
    {#if app.state === 'quit'}
      <h1 id="closed-title">Voice Pack Manager is closed</h1>
      <p id="closed-text">Everything is saved. You can close this tab. To continue, start Voice Pack Manager again.</p>
    {:else}
      <h1 id="closed-title">Voice Pack Manager isn't running</h1>
      <p id="closed-text">
        Start Voice Pack Manager again to continue; this page reloads by itself when it is back. Everything you did is saved.
      </p>
      <p class="waiting"><span class="spinner" aria-hidden="true"></span>Waiting for the app…</p>
    {/if}
  </div>
</div>

<style>
  .closed {
    position: fixed;
    inset: 0;
    z-index: 100;
    background: var(--ground);
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 24px;
  }
  .box {
    max-width: 440px;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 14px;
    text-align: center;
  }
  .logo {
    width: 56px;
    height: 56px;
    border-radius: 16px;
    background: var(--blue);
    color: #fff;
    display: flex;
    align-items: center;
    justify-content: center;
  }
  h1 {
    font-size: 24px;
  }
  p {
    color: var(--text-2);
    line-height: 1.5;
  }
  .waiting {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 14px;
    color: var(--muted);
  }
</style>
