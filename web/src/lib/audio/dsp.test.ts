import { describe, expect, it } from 'vitest';
import { activeRms, encodeWav16, fadeEdges, findSoundBounds, matchLoudness, peak, toMono, waveform } from './dsp';

const RATE = 16000;

/** silence, then a 440 Hz tone of `amp`, then silence (seconds). */
function toneWithSilence(before: number, tone: number, after: number, amp = 0.5): Float32Array {
  const out = new Float32Array(Math.round((before + tone + after) * RATE));
  const from = Math.round(before * RATE);
  const to = from + Math.round(tone * RATE);
  for (let i = from; i < to; i++) out[i] = amp * Math.sin((2 * Math.PI * 440 * i) / RATE);
  return out;
}

describe('dsp', () => {
  it('mixes to mono', () => {
    const m = toMono([Float32Array.from([1, 0.5]), Float32Array.from([0, -0.5])]);
    expect([...m]).toEqual([0.5, 0]);
  });

  it('finds the sound between silences', () => {
    const s = toneWithSilence(0.5, 1, 0.7);
    const { start, end } = findSoundBounds(s, RATE, { padding: 0.05 });
    expect(start / RATE).toBeCloseTo(0.45, 1);
    expect(end / RATE).toBeCloseTo(1.55, 1);
  });

  it('ignores low background noise when finding the sound', () => {
    const s = toneWithSilence(0.5, 1, 0.5);
    for (let i = 0; i < s.length; i++) s[i] += (((i * 7919) % 100) / 100 - 0.5) * 0.004;
    const { start } = findSoundBounds(s, RATE, { padding: 0 });
    expect(start / RATE).toBeCloseTo(0.5, 1);
  });

  it('keeps all of a sound without silence', () => {
    const s = new Float32Array(RATE); // all silent
    expect(findSoundBounds(s, RATE)).toEqual({ start: 0, end: RATE });
  });

  it('measures loudness of the audible part only', () => {
    const short = toneWithSilence(0, 1, 0);
    const padded = toneWithSilence(2, 1, 2);
    expect(activeRms(padded, RATE)).toBeCloseTo(activeRms(short, RATE), 2);
    expect(activeRms(short, RATE)).toBeCloseTo(0.5 / Math.SQRT2, 2);
  });

  it('matches loudness without clipping', () => {
    const quiet = toneWithSilence(0, 1, 0, 0.05);
    const louder = matchLoudness(quiet, RATE, 0.2);
    expect(activeRms(louder, RATE)).toBeCloseTo(0.2, 2);
    // A target that would clip is limited by the peak ceiling.
    const capped = matchLoudness(quiet, RATE, 0.9);
    expect(peak(capped)).toBeLessThanOrEqual(0.97 + 1e-6);
    // Near-silence is not blown up beyond maxGain.
    const faint = toneWithSilence(0, 1, 0, 0.001);
    expect(peak(matchLoudness(faint, RATE, 0.3))).toBeLessThanOrEqual(0.001 * 16 + 1e-6);
  });

  it('fades the edges', () => {
    const s = new Float32Array(1000).fill(1);
    const f = fadeEdges(s, RATE, 0.005); // 80 samples
    expect(f[0]).toBe(0);
    expect(f[999]).toBe(0);
    expect(f[500]).toBe(1);
    expect(f[40]).toBeCloseTo(0.5, 2);
  });

  it('encodes 16-bit WAV', () => {
    const bytes = encodeWav16(Float32Array.from([0, 1, -1, 2]), 44100);
    const v = new DataView(bytes.buffer);
    expect(new TextDecoder().decode(bytes.slice(0, 4))).toBe('RIFF');
    expect(v.getUint32(24, true)).toBe(44100);
    expect(v.getUint16(22, true)).toBe(1);
    expect(v.getUint32(40, true)).toBe(8);
    expect([0, 1, 2, 3].map((i) => v.getInt16(44 + 2 * i, true))).toEqual([0, 32767, -32768, 32767]);
  });

  it('draws a waveform', () => {
    const w = waveform(toneWithSilence(1, 1, 1), 30);
    expect(w).toHaveLength(30);
    expect(Math.max(...w)).toBe(1);
    expect(w[0]).toBe(0);
    expect(w[15]).toBeGreaterThan(0.9);
  });
});
