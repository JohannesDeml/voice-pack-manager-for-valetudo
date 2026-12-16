<script lang="ts">
  import PackDialogs from './components/PackDialogs.svelte';
  import Sidebar from './components/Sidebar.svelte';
  import Toasts from './components/Toasts.svelte';
  import Library from './views/Library.svelte';
  import PackEditor from './views/PackEditor.svelte';
  import { loadInfo, refreshPacks, router } from './lib/state.svelte';

  loadInfo();
  refreshPacks();
</script>

<div class="layout">
  <Sidebar />
  {#if router.route.name === 'pack'}
    <PackEditor packRef={router.route} />
  {:else}
    <Library />
  {/if}
</div>
<PackDialogs />
<Toasts />

<style>
  .layout {
    min-height: 100vh;
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
  }
</style>
