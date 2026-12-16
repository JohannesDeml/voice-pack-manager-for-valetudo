// Actions on whole packs (remix, duplicate, rename, delete, export, reveal),
// shared by the library and the pack view. Dialogs open through
// `packDialog`, which PackDialogs.svelte renders.

import type { MenuItem } from '../components/Menu.svelte';
import { api, type PackSummary } from './api';
import { openInstall } from './robot.svelte';
import { toastError } from './state.svelte';

export type PackDialogType = 'remix' | 'duplicate' | 'rename' | 'delete';

export const packDialog = $state<{ current: { type: PackDialogType; pack: PackSummary } | null }>({ current: null });

export function openPackDialog(type: PackDialogType, pack: PackSummary) {
  packDialog.current = { type, pack };
}

export function revealPack(pack: PackSummary) {
  api.reveal(pack).catch(toastError);
}

/** The "⋯" menu of a pack. */
export function packMenu(pack: PackSummary): MenuItem[] {
  const items: MenuItem[] =
    pack.kind === 'remix'
      ? [
          { label: 'Rename…', onselect: () => openPackDialog('rename', pack) },
          { label: 'Duplicate…', onselect: () => openPackDialog('duplicate', pack) },
          { label: 'Export as .pkg', href: api.exportUrl(pack), download: true },
        ]
      : [{ label: 'Remix…', onselect: () => openPackDialog('remix', pack) }];
  items.push(
    { label: 'Install on robot…', onselect: () => openInstall(pack) },
    { label: 'Show in folder', onselect: () => revealPack(pack) },
    'separator',
    { label: 'Delete…', onselect: () => openPackDialog('delete', pack), danger: true },
  );
  return items;
}
