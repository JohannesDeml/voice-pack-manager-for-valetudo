<script lang="ts" module>
  export type MenuItem =
    | { label: string; onselect: () => void; danger?: boolean }
    | { label: string; href: string; download?: boolean }
    | 'separator';
</script>

<script lang="ts">
  import Icon from './Icon.svelte';

  let { label, items }: { label: string; items: MenuItem[] } = $props();
  let open = $state(false);
  let root: HTMLElement;
  let list = $state<HTMLElement>();

  $effect(() => {
    if (open) list?.querySelector<HTMLElement>('[role=menuitem]')?.focus();
  });

  function outside(e: MouseEvent) {
    if (open && !root.contains(e.target as Node)) open = false;
  }

  function keydown(e: KeyboardEvent) {
    if (!open) return;
    const entries = [...(list?.querySelectorAll<HTMLElement>('[role=menuitem]') ?? [])];
    const i = entries.indexOf(document.activeElement as HTMLElement);
    if (e.key === 'Escape') {
      open = false;
      root.querySelector('button')?.focus();
    } else if (e.key === 'ArrowDown') {
      e.preventDefault();
      entries[(i + 1) % entries.length]?.focus();
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      entries[(i - 1 + entries.length) % entries.length]?.focus();
    }
  }
</script>

<svelte:window onclick={outside} />

<div class="menu" bind:this={root} onkeydown={keydown} role="presentation">
  <button class="btn icon-btn" aria-label={label} aria-haspopup="menu" aria-expanded={open} onclick={() => (open = !open)}>
    <Icon name="more" />
  </button>
  {#if open}
    <div class="list" role="menu" bind:this={list}>
      {#each items as item, i (i)}
        {#if item === 'separator'}
          <div class="sep" role="separator"></div>
        {:else if 'href' in item}
          <a role="menuitem" href={item.href} download={item.download ? '' : undefined} onclick={() => (open = false)}>{item.label}</a>
        {:else}
          <button
            role="menuitem"
            class:danger={item.danger}
            onclick={() => {
              open = false;
              item.onselect();
            }}>{item.label}</button>
        {/if}
      {/each}
    </div>
  {/if}
</div>

<style>
  .menu {
    position: relative;
  }
  .list {
    position: absolute;
    right: 0;
    top: calc(100% + 6px);
    z-index: 20;
    min-width: 200px;
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 6px;
    background: var(--surface);
    border: 1px solid var(--border-2);
    border-radius: 14px;
    box-shadow: 0 12px 28px rgba(14, 27, 44, 0.14);
  }
  .list a,
  .list button {
    display: flex;
    align-items: center;
    min-height: 40px;
    padding: 0 12px;
    border: 0;
    border-radius: 8px;
    background: transparent;
    font: inherit;
    font-size: 14px;
    color: var(--text);
    text-align: left;
    text-decoration: none;
    cursor: pointer;
  }
  .list a:hover,
  .list button:hover,
  .list a:focus-visible,
  .list button:focus-visible {
    background: #eef3fa;
    outline: 0;
  }
  .list .danger {
    color: var(--danger);
  }
  .sep {
    height: 1px;
    margin: 4px 0;
    background: var(--line);
  }
</style>
