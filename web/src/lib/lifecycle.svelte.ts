// Tells the app that this tab is open: a heartbeat every few seconds, and a
// goodbye when the tab closes. The app quits a while after its last tab
// closed. Also notices when the app was quit or stopped.

import { api } from './api';

export const app = $state({
  /** 'running', 'quit' (closed here) or 'lost' (not responding). */
  state: 'running' as 'running' | 'quit' | 'lost',
});

const tab = crypto.randomUUID();
const BEAT_EVERY = 15_000;
const RETRY_EVERY = 2_000;

let timer = 0;
let failures = 0;

async function beat() {
  clearTimeout(timer);
  if (app.state === 'quit') return;
  try {
    const res = await fetch(`/api/heartbeat?tab=${tab}`, { method: 'POST' });
    if (!res.ok) throw new Error(res.statusText);
    failures = 0;
    // The app came back (started again): load everything anew.
    if (app.state === 'lost') location.reload();
  } catch {
    // Quit in another tab, closed in the terminal, or quit by itself.
    if (++failures >= 2) app.state = 'lost';
  }
  timer = window.setTimeout(beat, failures > 0 ? RETRY_EVERY : BEAT_EVERY);
}

export function connect() {
  beat();
  // Background tabs get their timers slowed down; catch up when shown.
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') beat();
  });
  window.addEventListener('pagehide', () => {
    navigator.sendBeacon(`/api/bye?tab=${tab}`);
  });
  window.addEventListener('pageshow', (e) => {
    if (e.persisted) beat(); // back from the browser's page cache
  });
}

/** Quits the app. With force, also while an install is running. */
export async function quit(force = false) {
  await api.quit(force);
  app.state = 'quit';
  clearTimeout(timer);
}
