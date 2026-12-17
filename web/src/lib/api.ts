// Typed client for the Go API (internal/api).

export type Kind = 'official' | 'remix';
export type SoundStatus = 'original' | 'replaced' | 'recorded';

export interface PackRef {
  kind: Kind;
  slug: string;
}

export interface PackSummary extends PackRef {
  name: string;
  language?: string;
  base?: PackRef;
  source?: string;
  created: string;
  updated: string;
  soundCount: number;
  changedCount: number;
}

export interface Sound {
  name: string;
  title: string;
  category: string;
  status: SoundStatus;
  duration: number;
  sampleRate: number;
  channels: number;
  bitsPerSample: number;
  size: number;
  formatError?: string;
  /** Changes when the file changes; part of the sound's URL. */
  version: number;
}

export interface Category {
  id: string;
  title: string;
}

export interface PackDetail extends PackSummary {
  sounds: Sound[];
  categories: Category[];
}

export interface Info {
  version: string;
  dataDir: string;
  canQuit: boolean;
}

/** An official pack in the catalog of the Roborock app. */
export interface CatalogEntry {
  id: number;
  version: number;
  language?: string;
  /** English name, like "German". */
  name: string;
  /** The catalog's own title and subtitle, in the voice's language. */
  title: string;
  subtitle?: string;
  slug?: string;
  /** False when no pack file is known for the voice. */
  downloadable: boolean;
  previewable: boolean;
  /** The official pack in the library made from this entry. */
  pack?: PackRef;
  updateAvailable: boolean;
}

export interface Catalog {
  entries: CatalogEntry[];
  fetched: string;
  /** The catalog could not be fetched; this is the copy saved last time. */
  offline: boolean;
  error?: string;
}

export interface RobotSettings {
  address: string;
  username: string;
  hasPassword: boolean;
}

/** Settings to save or try; a missing password keeps the saved one. */
export interface RobotSettingsInput {
  address: string;
  username: string;
  password?: string;
}

export interface RobotStatus {
  name: string;
  address: string;
  valetudoVersion: string;
  voicePacks: boolean;
  canLocate: boolean;
  currentLanguage?: string;
  operation?: string;
}

export type InstallPhase = 'preparing' | 'connecting' | 'waiting' | 'downloading' | 'installing' | 'done' | 'failed';

export interface InstallJob {
  id: string;
  pack: PackRef;
  packName: string;
  robot: string;
  phase: InstallPhase;
  /** 0 to 1, or -1 if unknown. */
  progress: number;
  /** The phase a failed install stopped in. */
  failedIn?: InstallPhase;
  error?: string;
  hint?: string;
  /** The end of Valetudo's own log after a failure. */
  valetudoLog?: string[];
  url?: string;
  size: number;
  started: string;
  finished?: string;
}

export type ImportOptions =
  | { kind: 'official'; language: string; name?: string; source?: string }
  | { kind: 'remix'; name: string; source?: string };

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    /** What the user could try, for some errors. */
    readonly hint = '',
  ) {
    super(message);
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, init);
  } catch {
    throw new ApiError('The app is not running. Start Voice Pack Manager again.', 0);
  }
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new ApiError(body.error ?? res.statusText, res.status, body.hint);
  }
  return res.json() as Promise<T>;
}

const packPath = (r: PackRef) => `/api/packs/${r.kind}/${encodeURIComponent(r.slug)}`;
const soundPath = (r: PackRef, name: string) => `${packPath(r)}/sounds/${encodeURIComponent(name)}`;

const json = (method: string, body: unknown): RequestInit => ({
  method,
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify(body),
});

async function send(path: string, init: RequestInit): Promise<void> {
  const res = await fetch(path, init).catch(() => {
    throw new ApiError('The app is not running. Start Voice Pack Manager again.', 0);
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new ApiError(body.error ?? res.statusText, res.status, body.hint);
  }
}

export const api = {
  info: () => request<Info>('/api/info'),
  listPacks: () => request<PackSummary[]>('/api/packs'),
  getPack: (r: PackRef) => request<PackDetail>(packPath(r)),
  /** URL to play a sound; `version` makes the browser fetch a changed file anew. */
  soundUrl: (r: PackRef, name: string, version?: number) =>
    soundPath(r, name) + (version ? `?v=${version}` : ''),
  exportUrl: (r: PackRef) => `${packPath(r)}/export`,

  remix: (r: PackRef, name: string) => request<PackSummary>(`${packPath(r)}/remix`, json('POST', { name })),
  rename: (r: PackRef, name: string) => request<PackSummary>(packPath(r), json('PATCH', { name })),
  deletePack: (r: PackRef) => send(packPath(r), { method: 'DELETE' }),
  reveal: (r: PackRef) => send(`${packPath(r)}/reveal`, { method: 'POST' }),
  revealLibrary: () => send('/api/library/reveal', { method: 'POST' }),

  putSound: (r: PackRef, name: string, wav: Blob, status: 'replaced' | 'recorded') =>
    request<Sound>(`${soundPath(r, name)}?status=${status}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'audio/wav' },
      body: wav,
    }),
  revertSound: (r: PackRef, name: string) => request<Sound>(`${soundPath(r, name)}/revert`, { method: 'POST' }),

  catalog: (refresh = false) => request<Catalog>(`/api/catalog${refresh ? '?refresh=1' : ''}`),
  downloadCatalogPack: (id: number) => request<PackSummary>(`/api/catalog/${id}/download`, { method: 'POST' }),
  catalogPreviewUrl: (id: number, version: number) => `/api/catalog/${id}/preview?v=${version}`,

  robot: () => request<RobotSettings>('/api/robot'),
  saveRobot: (s: RobotSettingsInput) => request<RobotSettings>('/api/robot', json('PUT', s)),
  /** Connects to the robot, with the given settings or the saved ones. */
  checkRobot: (s?: RobotSettingsInput) =>
    request<RobotStatus>('/api/robot/check', s ? json('POST', s) : { method: 'POST' }),
  locateRobot: () => send('/api/robot/locate', { method: 'POST' }),
  install: (r: PackRef) => request<InstallJob>(`${packPath(r)}/install`, { method: 'POST' }),
  quit: (force = false) => send(`/api/quit${force ? '?force=1' : ''}`, { method: 'POST' }),
  installStatus: () => request<{ job: InstallJob | null }>('/api/install'),

  importPack(file: Blob, opts: ImportOptions) {
    const q = new URLSearchParams();
    for (const [k, v] of Object.entries(opts)) if (v) q.set(k, v);
    return request<PackSummary>(`/api/packs/import?${q}`, { method: 'POST', body: file });
  },
};
