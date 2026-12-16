// The robot's settings and the install that is running, shared by the
// sidebar, the install dialog and the robot settings.

import { api, type InstallJob, type PackSummary, type RobotSettings } from './api';
import { toast } from './state.svelte';

export const robot = $state({
  settings: null as RobotSettings | null,
  /** The robot's name once a connection worked, like "Roborock S5". */
  name: '',
  /** The current or last install. */
  job: null as InstallJob | null,
  /** The pack the install dialog is open for. */
  dialogPack: null as PackSummary | null,
  settingsOpen: false,
});

export async function loadRobot() {
  try {
    robot.settings = await api.robot();
    const { job } = await api.installStatus();
    robot.job = job;
    if (job && active(job)) watchInstall();
  } catch {
    // The library view shows when the app can't be reached.
  }
}

export const active = (j: InstallJob) => j.phase !== 'done' && j.phase !== 'failed';

export function openInstall(pack: PackSummary) {
  robot.dialogPack = pack;
}

/** Opens the install dialog for a running install's pack. */
export function showInstall(job: InstallJob, packs: PackSummary[]) {
  const pack = packs.find((p) => p.kind === job.pack.kind && p.slug === job.pack.slug);
  // The pack may be gone from the list (deleted) or not loaded yet; the
  // dialog only needs its name and where it is.
  robot.dialogPack = pack ?? ({ ...job.pack, name: job.packName } as PackSummary);
}

let watching = false;

/** Follows the running install until it ends. Tells about the end with a
 *  toast when the install dialog is closed. */
export async function watchInstall() {
  if (watching) return;
  watching = true;
  try {
    for (;;) {
      await new Promise((r) => setTimeout(r, 700));
      let job: InstallJob | null;
      try {
        job = (await api.installStatus()).job;
      } catch {
        continue; // keep trying; the server may be busy
      }
      robot.job = job;
      if (!job || !active(job)) {
        // Unless the dialog shows this very install, tell how it ended.
        const shown = robot.dialogPack?.kind === job?.pack.kind && robot.dialogPack?.slug === job?.pack.slug;
        if (job && !shown) {
          if (job.phase === 'done') toast(`Installed “${job.packName}” on ${job.robot}`);
          else toast(`Installing “${job.packName}” failed: ${job.error}`, 'error');
        }
        return;
      }
    }
  } finally {
    watching = false;
  }
}

export async function startInstall(pack: PackSummary) {
  robot.job = await api.install(pack);
  watchInstall();
}
