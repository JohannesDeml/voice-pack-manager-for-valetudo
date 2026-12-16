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
