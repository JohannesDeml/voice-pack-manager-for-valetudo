<script lang="ts">
  import ConfirmDialog from './ConfirmDialog.svelte';
  import NameDialog from './NameDialog.svelte';
  import { api, type PackSummary } from '../lib/api';
  import { packDialog } from '../lib/packActions.svelte';
  import { href, refreshPacks, router, toast } from '../lib/state.svelte';

  const close = () => (packDialog.current = null);

  async function created(p: PackSummary, message: string) {
    await refreshPacks();
    location.hash = href.pack(p);
    toast(message);
  }
</script>

{#if packDialog.current}
  {@const { type, pack } = packDialog.current}
  {#key packDialog.current}
    {#if type === 'remix'}
      <NameDialog
        title="Remix “{pack.name}”"
        description="Creates your own copy to change. The original stays untouched."
        initial="My {pack.name}"
        submitLabel="Create remix"
        onclose={close}
        onsubmit={async (name) => created(await api.remix(pack, name), `Created “${name}”`)} />
    {:else if type === 'duplicate'}
      <NameDialog
        title="Duplicate “{pack.name}”"
        description="Creates a copy with all your changes."
        initial="{pack.name} copy"
        submitLabel="Duplicate"
        onclose={close}
        onsubmit={async (name) => created(await api.remix(pack, name), `Created “${name}”`)} />
    {:else if type === 'rename'}
      <NameDialog
        title="Rename “{pack.name}”"
        initial={pack.name}
        submitLabel="Rename"
        onclose={close}
        onsubmit={async (name) => {
          await api.rename(pack, name);
          await refreshPacks();
        }} />
    {:else if type === 'delete'}
      <ConfirmDialog
        title="Delete “{pack.name}”?"
        message={pack.kind === 'remix'
          ? 'Its sounds, including your recordings, are deleted from this computer. Export it first if you want to keep a copy.'
          : 'You can import it again later. Your remixes of it keep their sounds, but can no longer revert sounds to the original.'}
        confirmLabel="Delete pack"
        onclose={close}
        onconfirm={async () => {
          await api.deletePack(pack);
          const r = router.route;
          if (r.name === 'pack' && r.kind === pack.kind && r.slug === pack.slug) location.hash = href.library;
          await refreshPacks();
          toast(`Deleted “${pack.name}”`);
        }} />
    {/if}
  {/key}
{/if}
