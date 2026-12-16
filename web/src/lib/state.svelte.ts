// App-wide state: the current route, the pack list and the audio player.

import { api, type PackRef, type PackSummary } from './api';

// --- Routing (hash based, so the Go server only serves index.html) ---

export type Route = { name: 'library' } | ({ name: 'pack' } & PackRef);

function parseHash(hash: string): Route {
  const m = /^#\/packs\/(official|remix)\/([a-z0-9-]+)$/.exec(hash);
  return m ? { name: 'pack', kind: m[1] as PackRef['kind'], slug: m[2] } : { name: 'library' };
}

export const router = $state({ route: parseHash(location.hash) });
window.addEventListener('hashchange', () => {
  router.route = parseHash(location.hash);
});

export const href = {
  library: '#/',
  pack: (r: PackRef) => `#/packs/${r.kind}/${r.slug}`,
};

// --- Packs, shared by the sidebar and the library view ---

export const library = $state({
  packs: [] as PackSummary[],
  loaded: false,
  error: '',
  dataDir: '',
  version: '',
  canQuit: false,
});

export async function refreshPacks() {
  try {
    library.packs = await api.listPacks();
    library.error = '';
  } catch (e) {
    library.error = (e as Error).message;
  } finally {
    library.loaded = true;
  }
}

export async function loadInfo() {
  try {
    const info = await api.info();
    library.dataDir = info.dataDir;
    library.version = info.version;
    library.canQuit = info.canQuit;
  } catch {
    // shown through refreshPacks' error
  }
}

// --- Audio player: one sound at a time ---

const audio = new Audio();
audio.preload = 'auto';

export const player = $state({
  src: '',
  playing: false,
  time: 0,
  duration: 0,
});

let frame = 0;
function tick() {
  player.time = audio.currentTime;
  if (!audio.paused) frame = requestAnimationFrame(tick);
}

audio.addEventListener('play', () => {
  player.playing = true;
  cancelAnimationFrame(frame);
  frame = requestAnimationFrame(tick);
});
audio.addEventListener('pause', () => {
  player.playing = false;
});
audio.addEventListener('ended', () => {
  player.playing = false;
  player.time = 0;
});
audio.addEventListener('loadedmetadata', () => {
  player.duration = audio.duration;
});

/** Plays src, or pauses it if it is the one playing. */
export function togglePlay(src: string) {
  if (player.src === src && !audio.paused) {
    audio.pause();
    return;
  }
  if (player.src !== src) {
    audio.src = src;
    player.src = src;
    player.time = 0;
    player.duration = 0;
  }
  audio.play().catch(() => {
    player.playing = false;
  });
}

export function stopPlayback() {
  audio.pause();
  player.src = '';
  player.time = 0;
}

// --- Notifications ---

export interface Toast {
  id: number;
  text: string;
  kind: 'info' | 'error';
}

export const toasts = $state<Toast[]>([]);
let toastId = 0;

/** Shows a short message at the bottom of the window. */
export function toast(text: string, kind: Toast['kind'] = 'info') {
  const id = ++toastId;
  toasts.push({ id, text, kind });
  setTimeout(() => dismissToast(id), kind === 'error' ? 8000 : 4000);
}

export function dismissToast(id: number) {
  const i = toasts.findIndex((t) => t.id === id);
  if (i >= 0) toasts.splice(i, 1);
}

/** Shows an error as a toast. */
export function toastError(e: unknown) {
  toast(e instanceof Error ? e.message : String(e), 'error');
}
