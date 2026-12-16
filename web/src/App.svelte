<script lang="ts">
  import ClosedScreen from './components/ClosedScreen.svelte';
  import InstallDialog from './components/InstallDialog.svelte';
  import PackDialogs from './components/PackDialogs.svelte';
  import RobotDialog from './components/RobotDialog.svelte';
  import Sidebar from './components/Sidebar.svelte';
  import Toasts from './components/Toasts.svelte';
  import Library from './views/Library.svelte';
  import PackEditor from './views/PackEditor.svelte';
  import { app, connect } from './lib/lifecycle.svelte';
  import { loadRobot, robot } from './lib/robot.svelte';
  import { loadInfo, refreshPacks, router } from './lib/state.svelte';

  loadInfo();
  refreshPacks();
  loadRobot();
  connect();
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
{#if robot.dialogPack}
  {#key robot.dialogPack}
    <InstallDialog pack={robot.dialogPack} onclose={() => (robot.dialogPack = null)} />
  {/key}
{/if}
{#if robot.settingsOpen}
  <RobotDialog onclose={() => (robot.settingsOpen = false)} />
{/if}
{#if app.state !== 'running'}
  <ClosedScreen />
{/if}
<Toasts />

<style>
  .layout {
    min-height: 100vh;
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
  }
</style>
