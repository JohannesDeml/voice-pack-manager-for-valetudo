// Replacing sounds of a remix with audio files or recordings.

import { api, type PackDetail, type PackRef, type Sound } from './api';
import { type Bounds } from './audio/dsp';
import { type Clip, decode, load, prepare } from './audio/process';

/** File name without folder and extension, lower case: "No_Power.mp3" → "no_power". */
export function baseName(fileName: string): string {
  const file = fileName.split(/[\\/]/).pop() ?? fileName;
  const dot = file.lastIndexOf('.');
  return (dot > 0 ? file.slice(0, dot) : file).toLowerCase();
}

/** Pairs dropped files with the sounds of the same name; the rest is unmatched. */
export function matchFiles<F extends { name: string }, S extends { name: string }>(files: F[], sounds: S[]) {
  const byBase = new Map(sounds.map((s) => [baseName(s.name), s]));
  const matched: [F, S][] = [];
  const unmatched: F[] = [];
  for (const f of files) {
    const s = byBase.get(baseName(f.name));
    if (s) matched.push([f, s]);
    else unmatched.push(f);
  }
  return { matched, unmatched };
}

/**
 * The sound a replacement should be as loud as: the original from the pack
 * this remix is based on, or else the current file. Null if neither loads.
 */
export async function loadReference(pack: PackDetail, sound: Sound): Promise<Clip | null> {
  const urls: string[] = [];
  if (pack.base) urls.push(api.soundUrl(pack.base, sound.name));
  urls.push(api.soundUrl(pack, sound.name, sound.version));
  for (const url of urls) {
    try {
      return await load(url);
    } catch {
      // try the next one
    }
  }
  return null;
}

/** Converts audio to the sound's format and uploads it. Returns the new sound. */
export async function replaceSound(
  pack: PackDetail,
  sound: Sound,
  audio: Blob | Clip,
  status: 'replaced' | 'recorded',
  trim: Bounds | 'auto' = 'auto',
): Promise<Sound> {
  const clip = audio instanceof Blob ? await decode(audio) : audio;
  const reference = await loadReference(pack, sound);
  const wav = await prepare(clip, { targetRate: sound.sampleRate, reference, trim });
  return api.putSound(pack as PackRef, sound.name, wav, status);
}

/**
 * What can be told about dragged files before they are dropped. Browsers
 * show only their types then (no names), and some show not even those.
 *   ok       audio (or a video, whose sound track can be used)
 *   unknown  no type given: only trying tells
 *   bad      not audio, such as an image or a text file
 */
export type DragCheck = 'ok' | 'unknown' | 'bad';

const AUDIO_CONTAINERS = ['video/mp4', 'video/webm', 'video/ogg', 'video/quicktime', 'application/ogg'];

export function checkFileType(type: string): DragCheck {
  const t = type.toLowerCase().split(';')[0].trim();
  if (!t) return 'unknown';
  return t.startsWith('audio/') || AUDIO_CONTAINERS.includes(t) ? 'ok' : 'bad';
}

/** Checks the dragged files: the best of them, or only the first. */
export function checkDraggedTypes(types: string[], firstOnly = false): DragCheck {
  if (types.length === 0) return 'unknown';
  const checks = (firstOnly ? types.slice(0, 1) : types).map(checkFileType);
  if (checks.includes('ok')) return 'ok';
  return checks.includes('unknown') ? 'unknown' : 'bad';
}
