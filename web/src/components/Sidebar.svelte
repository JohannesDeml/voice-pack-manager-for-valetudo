<script lang="ts">
  import Icon from './Icon.svelte';
  import { href, library, router } from '../lib/state.svelte';

  const ownPacks = $derived(library.packs.filter((p) => p.kind === 'remix'));
  const current = $derived(router.route.name === 'pack' ? router.route : null);
</script>

<nav class="side" aria-label="Main">
  <a class="brand" href={href.library}>
    <span class="logo"><Icon name="speaker" size={20} /></span>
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

  <div class="saved">
    <span class="saved-title"><span class="ok"><Icon name="check" size={16} /></span>All changes are saved</span>
    {#if library.dataDir}
      <span class="path" title={library.dataDir}>{library.dataDir}</span>
    {/if}
  </div>
</nav>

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
    width: 36px;
    height: 36px;
    border-radius: 10px;
    background: var(--blue);
    display: flex;
    align-items: center;
    justify-content: center;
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
  .saved {
    margin-top: auto;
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
  .path {
    font-size: 12px;
    line-height: 1.5;
    color: var(--side-muted);
    overflow-wrap: anywhere;
  }
</style>
