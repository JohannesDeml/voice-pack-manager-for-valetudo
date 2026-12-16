// Pure audio helpers working on mono Float32 samples in [-1, 1]. No browser
// APIs here, so everything is unit-tested.

export interface Bounds {
  /** First sample to keep. */
  start: number;
  /** One past the last sample to keep. */
  end: number;
}

/** Mixes channels down to one by averaging. */
export function toMono(channels: Float32Array[]): Float32Array {
  if (channels.length === 1) return channels[0].slice();
  const n = Math.min(...channels.map((c) => c.length));
  const out = new Float32Array(n);
  for (const c of channels) for (let i = 0; i < n; i++) out[i] += c[i];
  for (let i = 0; i < n; i++) out[i] /= channels.length;
  return out;
}

export function peak(samples: Float32Array): number {
  let p = 0;
  for (const s of samples) p = Math.max(p, Math.abs(s));
  return p;
}

/**
 * Finds where the sound starts and ends, ignoring quiet parts at both ends.
 * A 10 ms block counts as sound when its peak reaches `threshold` of the
 * overall peak (and is above a fixed noise floor). `padding` seconds are
 * kept around the sound so words don't start abruptly.
 */
export function findSoundBounds(
  samples: Float32Array,
  sampleRate: number,
  { threshold = 0.06, padding = 0.06 } = {},
): Bounds {
  const block = Math.max(1, Math.round(sampleRate * 0.01));
  const gate = Math.max(0.008, threshold * peak(samples));
  let first = -1;
  let last = -1;
  for (let b = 0; b * block < samples.length; b++) {
    const from = b * block;
    const to = Math.min(samples.length, from + block);
    let p = 0;
    for (let i = from; i < to; i++) p = Math.max(p, Math.abs(samples[i]));
    if (p >= gate) {
      if (first < 0) first = from;
      last = to;
    }
  }
  if (first < 0) return { start: 0, end: samples.length };
  const pad = Math.round(padding * sampleRate);
  return { start: Math.max(0, first - pad), end: Math.min(samples.length, last + pad) };
}

/**
 * Loudness of the audible part: the RMS over 20 ms windows that are not
 * near-silent. Pauses between words thus don't make a sound seem quieter.
 */
export function activeRms(samples: Float32Array, sampleRate: number): number {
  const win = Math.max(1, Math.round(sampleRate * 0.02));
  const windows: number[] = [];
  for (let from = 0; from < samples.length; from += win) {
    const to = Math.min(samples.length, from + win);
    let sum = 0;
    for (let i = from; i < to; i++) sum += samples[i] * samples[i];
    windows.push(sum / (to - from));
  }
  if (windows.length === 0) return 0;
  const loudest = Math.max(...windows);
  if (loudest === 0) return 0;
  const active = windows.filter((w) => w >= loudest * 0.01); // within 20 dB of the loudest window
  return Math.sqrt(active.reduce((a, b) => a + b, 0) / active.length);
}

/**
 * Scales samples so their active loudness matches `targetRms`, without
 * clipping (peaks stay below `ceiling`) and without boosting more than
 * `maxGain` (so a near-silent recording isn't blown up into noise).
 */
export function matchLoudness(
  samples: Float32Array,
  sampleRate: number,
  targetRms: number,
  { ceiling = 0.97, maxGain = 16 } = {},
): Float32Array {
  const rms = activeRms(samples, sampleRate);
  const p = peak(samples);
  if (rms === 0 || p === 0 || targetRms <= 0) return samples.slice();
  const gain = Math.min(targetRms / rms, ceiling / p, maxGain);
  return samples.map((s) => s * gain);
}

/** Fades the first and last `seconds` in and out, against clicks. */
export function fadeEdges(samples: Float32Array, sampleRate: number, seconds = 0.008): Float32Array {
  const out = samples.slice();
  const n = Math.min(Math.round(seconds * sampleRate), Math.floor(out.length / 2));
  for (let i = 0; i < n; i++) {
    const g = i / n;
    out[i] *= g;
    out[out.length - 1 - i] *= g;
  }
  return out;
}

/** Encodes mono samples as a 16-bit PCM WAV file. */
export function encodeWav16(samples: Float32Array, sampleRate: number): Uint8Array<ArrayBuffer> {
  const bytes = new Uint8Array(44 + samples.length * 2);
  const v = new DataView(bytes.buffer);
  const ascii = (off: number, s: string) => [...s].forEach((c, i) => v.setUint8(off + i, c.charCodeAt(0)));
  ascii(0, 'RIFF');
  v.setUint32(4, 36 + samples.length * 2, true);
  ascii(8, 'WAVEfmt ');
  v.setUint32(16, 16, true); // fmt chunk size
  v.setUint16(20, 1, true); // PCM
  v.setUint16(22, 1, true); // mono
  v.setUint32(24, sampleRate, true);
  v.setUint32(28, sampleRate * 2, true); // byte rate
  v.setUint16(32, 2, true); // block align
  v.setUint16(34, 16, true); // bits per sample
  ascii(36, 'data');
  v.setUint32(40, samples.length * 2, true);
  for (let i = 0; i < samples.length; i++) {
    const s = Math.max(-1, Math.min(1, samples[i]));
    v.setInt16(44 + i * 2, Math.round(s < 0 ? s * 0x8000 : s * 0x7fff), true);
  }
  return bytes;
}

/** Peak levels (0–1) of `bars` equal slices, for drawing a waveform. */
export function waveform(samples: Float32Array, bars: number): number[] {
  const out: number[] = [];
  const size = samples.length / bars;
  for (let b = 0; b < bars; b++) {
    let p = 0;
    const end = Math.min(samples.length, Math.floor((b + 1) * size));
    for (let i = Math.floor(b * size); i < end; i++) p = Math.max(p, Math.abs(samples[i]));
    out.push(p);
  }
  const top = Math.max(...out, 1e-9);
  return out.map((p) => p / top);
}
