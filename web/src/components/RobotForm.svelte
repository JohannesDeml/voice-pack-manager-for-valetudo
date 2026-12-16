<script lang="ts">
  // Asks for the robot's address (and Valetudo's login, if it has one),
  // tries it, and saves it once the robot answered.
  import Icon from './Icon.svelte';
  import { api, ApiError, type RobotStatus } from '../lib/api';
  import { robot } from '../lib/robot.svelte';

  let {
    submitLabel = 'Connect',
    onconnected,
    oncancel,
  }: {
    submitLabel?: string;
    onconnected: (status: RobotStatus) => void;
    oncancel?: () => void;
  } = $props();

  const saved = robot.settings;
  let address = $state(saved?.address.replace(/^http:\/\//, '') ?? '');
  let username = $state(saved?.username ?? '');
  let password = $state('');
  let showLogin = $state(!!saved?.username || !!saved?.hasPassword);
  let busy = $state(false);
  let error = $state('');
  let hint = $state('');

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = hint = '';
    // An empty password field keeps the saved password.
    const input = {
      address: address.trim(),
      username: showLogin ? username.trim() : '',
      ...(showLogin ? (password ? { password } : {}) : { password: '' }),
    };
    try {
      const status = await api.checkRobot(input);
      robot.settings = await api.saveRobot(input);
      robot.name = status.name;
      onconnected(status);
    } catch (err) {
      error = (err as Error).message;
      hint = err instanceof ApiError ? err.hint : '';
      if (err instanceof ApiError && /login/i.test(err.message)) showLogin = true;
    } finally {
      busy = false;
    }
  }
</script>

<form class="robot-form" onsubmit={submit}>
  <label class="field">
    Robot address
    <input class="input" bind:value={address} required placeholder="192.168.1.50" autocomplete="off" spellcheck="false" />
    <span class="help">The address you open Valetudo with in your browser, for example <span class="mono">192.168.1.50</span> or <span class="mono">valetudo-robot.local</span>.</span>
  </label>

  {#if showLogin}
    <div class="login">
      <label class="field">
        Username
        <input class="input" bind:value={username} autocomplete="username" />
      </label>
      <label class="field">
        Password
        <input
          class="input"
          type="password"
          bind:value={password}
          autocomplete="current-password"
          placeholder={saved?.hasPassword ? 'Saved' : ''} />
      </label>
    </div>
  {:else}
    <button type="button" class="link" onclick={() => (showLogin = true)}>Valetudo asks for a login?</button>
  {/if}

  {#if error}
    <div class="problem" role="alert">
      <Icon name="alert" />
      <span><strong>{error}</strong>{#if hint}<br />{hint}{/if}</span>
    </div>
  {/if}

  <div class="modal-actions">
    {#if oncancel}<button type="button" class="btn" onclick={oncancel}>Cancel</button>{/if}
    <button type="submit" class="btn primary" disabled={busy || !address.trim()}>
      {#if busy}<span class="spinner" aria-hidden="true"></span>Connecting…{:else}{submitLabel}{/if}
    </button>
  </div>
</form>

<style>
  .robot-form {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .help {
    font-weight: 400;
    color: var(--muted);
    line-height: 1.5;
  }
  .login {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
    gap: 12px;
  }
  .link {
    align-self: flex-start;
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    font-size: 13px;
    color: var(--blue-dark);
    text-decoration: underline;
    cursor: pointer;
  }
  .problem {
    display: flex;
    gap: 10px;
    align-items: flex-start;
    padding: 12px 14px;
    border-radius: 12px;
    background: #fdecea;
    color: var(--danger);
    font-size: 14px;
    line-height: 1.5;
  }
</style>
