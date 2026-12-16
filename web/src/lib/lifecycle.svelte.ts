// Keeps an event stream to the app open while this tab is: the app counts
// open tabs and quits a while after the last one closed. Also notices when
// the app was quit (here, in another tab, or in the terminal).

import { api } from './api';

export const app = $state({
  /** 'running', 'quit' (closed on purpose) or 'lost' (stopped responding). */
  state: 'running' as 'running' | 'quit' | 'lost',
});

let source: EventSource | null = null;
let lostTimer = 0;

export function connect() {
  source = new EventSource('/api/events');
  source.addEventListener('hello', () => {
    clearTimeout(lostTimer);
    // The app came back (started again): load everything anew.
    if (app.state === 'lost') location.reload();
  });
  source.addEventListener('quit', () => {
    app.state = 'quit';
    source?.close();
  });
  source.addEventListener('error', () => {
    if (app.state !== 'running') return;
    // The browser reconnects by itself; only say so if that keeps failing.
    clearTimeout(lostTimer);
    lostTimer = window.setTimeout(() => {
      if (app.state === 'running') app.state = 'lost';
    }, 4000);
  });
}

/** Quits the app. With force, also while an install is running. */
export async function quit(force = false) {
  await api.quit(force);
  app.state = 'quit';
  source?.close();
}
