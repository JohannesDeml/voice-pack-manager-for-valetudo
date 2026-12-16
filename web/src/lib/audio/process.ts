// Turns any audio the browser can decode into a sound the robot can play:
// 16-bit mono PCM WAV at the sample rate of the sound it replaces, trimmed
// and as loud as the original.

import { activeRms, type Bounds, encodeWav16, fadeEdges, findSoundBounds, matchLoudness, peak, toMono } from './dsp';

/** Mono audio. */
export interface Clip {
  samples: Float32Array;
  sampleRate: number;
}

let ctx: AudioContext | null = null;

/** The app's shared AudioContext (created on first use, after a user gesture). */
export function audioContext(): AudioContext {
  ctx ??= new AudioContext();
  return ctx;
}

/** Decodes an audio file (WAV, MP3, M4A, OGG, …, whatever the browser supports). */
export async function decode(data: ArrayBuffer | Blob): Promise<Clip> {
  const bytes = data instanceof Blob ? await data.arrayBuffer() : data.slice(0);
  let buffer: AudioBuffer;
  try {
    buffer = await audioContext().decodeAudioData(bytes);
  } catch {
    throw new Error('This file could not be read as audio. Try WAV, MP3 or M4A.');
  }
  const channels = Array.from({ length: buffer.numberOfChannels }, (_, i) => buffer.getChannelData(i));
  return { samples: toMono(channels), sampleRate: buffer.sampleRate };
}

/** Fetches and decodes a sound from the server. */
export async function load(url: string): Promise<Clip> {
  const res = await fetch(url);
  if (!res.ok) throw new Error(`Could not load ${url}`);
  return decode(await res.arrayBuffer());
}

/** Resamples with the browser's own (good) resampler. */
export async function resample(clip: Clip, rate: number): Promise<Float32Array> {
  if (clip.sampleRate === rate) return clip.samples;
  const length = Math.max(1, Math.ceil((clip.samples.length * rate) / clip.sampleRate));
  const offline = new OfflineAudioContext(1, length, rate);
  const buffer = offline.createBuffer(1, Math.max(1, clip.samples.length), clip.sampleRate);
  buffer.copyToChannel(clip.samples as Float32Array<ArrayBuffer>, 0);
  const source = offline.createBufferSource();
  source.buffer = buffer;
  source.connect(offline.destination);
  source.start();
  const rendered = await offline.startRendering();
  return rendered.getChannelData(0).slice();
}

export interface PrepareOptions {
  /** Sample rate of the sound being replaced. */
  targetRate: number;
  /** The original sound: the new one is made as loud as it. */
  reference?: Clip | null;
  /** Part to keep, in samples of the input; 'auto' cuts silence at both ends. */
  trim?: Bounds | 'auto';
}

/** Converts a clip into the WAV file to upload. */
export async function prepare(clip: Clip, opts: PrepareOptions): Promise<Blob> {
  const bounds =
    opts.trim === 'auto'
      ? findSoundBounds(clip.samples, clip.sampleRate)
      : (opts.trim ?? { start: 0, end: clip.samples.length });
  const part = clip.samples.subarray(bounds.start, bounds.end);
  if (part.length < clip.sampleRate * 0.05 || peak(part) === 0) {
    throw new Error('The sound is empty or silent.');
  }

  let out = await resample({ samples: part, sampleRate: clip.sampleRate }, opts.targetRate);
  const target = opts.reference ? activeRms(opts.reference.samples, opts.reference.sampleRate) : 0;
  // Without a reference, aim for a typical voice level of the stock packs.
  out = matchLoudness(out, opts.targetRate, target > 0 ? target : 0.12);
  out = fadeEdges(out, opts.targetRate);
  return new Blob([encodeWav16(out, opts.targetRate)], { type: 'audio/wav' });
}
