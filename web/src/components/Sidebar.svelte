<script lang="ts">
  import Icon from './Icon.svelte';
  import logo from '../assets/icon.svg';
  import ConfirmDialog from './ConfirmDialog.svelte';
  import { quit } from '../lib/lifecycle.svelte';
  import { active, robot, showInstall } from '../lib/robot.svelte';
  import { href, library, router, toastError } from '../lib/state.svelte';

  let confirmQuit = $state(false);

  function onQuit() {
    if (robot.job && active(robot.job)) confirmQuit = true;
    else quit().catch(toastError);
  }

  const robotLabel = $derived(robot.name || robot.settings?.address.replace(/^https?:\/\//, '') || '');
  const running = $derived(robot.job && active(robot.job) ? robot.job : null);

  const ownPacks = $derived(library.packs.filter((p) => p.kind === 'remix'));
  const current = $derived(router.route.name === 'pack' ? router.route : null);
</script>

<nav class="side" aria-label="Main">
  <a class="brand" href={href.library}>
    <img class="logo" src={logo} alt="" width="36" height="36" />
    <span class="brand-text">
      <strong>Voice Pack Manager</strong>
      <small>for Valetudo</small>
    </span>
  </a>

  <div class="links">
    <a href={href.library} class:active={router.route.name === 'library'}>Voice packs</a>
    {#each ownPacks as p (p.slug)}
      <a
        href={href.pack(p)}
        class="sub"
        class:active={current?.kind === p.kind && current.slug === p.slug}>{p.name}</a>
    {/each}
  </div>

  <div class="robot">
    <button class="robot-btn" onclick={() => (robot.settingsOpen = true)}>
      <span class="robot-icon"><Icon name="robot" size={18} /></span>
      <span class="robot-text">
        <strong>{robotLabel ? 'Robot' : 'Set up your robot'}</strong>
        <small>{robotLabel || 'To install packs'}</small>
      </span>
      <Icon name="settings" size={16} />
    </button>
    {#if running}
      <button class="install-status" onclick={() => showInstall(running, library.packs)}>
        <span class="spinner" aria-hidden="true"></span>
        Installing “{running.packName}”…
      </button>
    {/if}
  </div>

  <div class="saved">
    <span class="saved-title"><span class="ok"><Icon name="check" size={16} /></span>All changes are saved</span>
    {#if library.dataDir}
      <span class="path" title={library.dataDir}>{library.dataDir}</span>
    {/if}
  </div>

  <div class="footer">
    <span class="meta">
      {#if library.version}<span class="version" title="Voice Pack Manager {library.version}">Version {library.version}</span>{/if}
      <a class="licenses" href="/api/licenses" target="_blank" rel="noopener">Licenses</a>
    </span>
    {#if library.canQuit}
      <button class="quit" onclick={onQuit}><Icon name="power" size={16} />Quit app</button>
    {/if}
  </div>
</nav>

{#if confirmQuit}
  <ConfirmDialog
    title="Quit while installing?"
    message="A voice pack is being installed. The robot downloads it from this computer, so quitting now may stop the install."
    confirmLabel="Quit anyway"
    onclose={() => (confirmQuit = false)}
    onconfirm={() => quit(true)} />
{/if}

<style>
  .side {
    flex: 1 1 232px;
    max-width: 100%;
    box-sizing: border-box;
    padding: 24px 16px;
    background: var(--navy);
    color: #fff;
    display: flex;
    flex-direction: column;
    gap: 28px;
  }
  @media (min-width: 900px) {
    .side {
      position: sticky;
      top: 0;
      height: 100vh;
      max-width: 260px;
    }
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 0 8px;
    color: #fff;
    text-decoration: none;
  }
  .logo {
    flex: none;
    width: 36px;
    height: 36px;
  }
  .brand-text {
    display: flex;
    flex-direction: column;
  }
  .brand-text strong {
    font-size: 15px;
  }
  .brand-text small {
    font-size: 12px;
    color: var(--side-muted);
  }
  .links {
    display: flex;
    flex-direction: column;
    gap: 4px;
    overflow-y: auto;
  }
  .links a {
    padding: 12px;
    border-radius: 10px;
    color: var(--side-text);
    text-decoration: none;
    font-size: 14px;
  }
  .links a.sub {
    margin-left: 14px;
    padding: 10px 12px;
    color: #b9c7da;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .links a:hover {
    background: var(--navy-2);
    color: #fff;
  }
  .links a.active {
    background: var(--navy-3);
    color: #fff;
    font-weight: 600;
  }
  .robot {
    margin-top: auto;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .robot-btn,
  .install-status {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    padding: 10px 12px;
    border: 0;
    border-radius: 12px;
    background: transparent;
    color: var(--side-text);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .robot-btn:hover,
  .install-status:hover {
    background: var(--navy-2);
    color: #fff;
  }
  .robot-icon {
    width: 32px;
    height: 32px;
    flex: none;
    border-radius: 9px;
    background: var(--navy-3);
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .robot-text {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 1px;
  }
  .robot-text strong {
    font-size: 14px;
  }
  .robot-text small {
    font-size: 12px;
    color: var(--side-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .install-status {
    font-size: 13px;
    color: #b9c7da;
  }
  .saved {
    padding: 14px;
    border-radius: 12px;
    background: var(--navy-2);
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .saved-title {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 600;
    font-size: 14px;
  }
  .ok {
    color: var(--ok);
    display: flex;
  }
  .footer {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 4px;
  }
  .quit {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 40px;
    padding: 0 12px;
    border: 0;
    border-radius: 10px;
    background: transparent;
    color: var(--side-text);
    font: inherit;
    font-size: 14px;
    cursor: pointer;
  }
  .quit:hover {
    background: var(--navy-2);
    color: #fff;
  }
  .meta {
    display: flex;
    align-items: baseline;
    gap: 12px;
    max-width: 100%;
    padding: 0 12px;
    box-sizing: border-box;
    font-size: 12px;
    color: var(--side-muted);
  }
  .version {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .licenses {
    flex: none;
    color: inherit;
  }
  .licenses:hover {
    color: #fff;
  }
  .path {
    font-size: 12px;
    line-height: 1.5;
    color: var(--side-muted);
    overflow-wrap: anywhere;
  }
</style>
