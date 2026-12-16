import { describe, expect, it } from 'vitest';
import { formatDuration, formatRate, guessImport, languageName, relativeTime } from './format';

describe('format', () => {
  it('formats durations', () => {
    expect(formatDuration(1.7)).toBe('1.7 s');
    expect(formatDuration(0.83)).toBe('0.8 s');
    expect(formatDuration(12.4)).toBe('12 s');
    expect(formatDuration(0)).toBe('–');
  });

  it('formats sample rates', () => {
    expect(formatRate(16000)).toBe('16 kHz');
    expect(formatRate(44100)).toBe('44.1 kHz');
  });

  it('names languages', () => {
    expect(languageName('de')).toBe('German');
    expect(languageName('xx-not-a-code!')).toBe('xx-not-a-code!');
  });

  it('formats relative times', () => {
    const now = new Date('2026-12-16T12:00:00Z');
    expect(relativeTime('2026-12-16T11:59:30Z', now)).toBe('just now');
    expect(relativeTime('2026-12-16T11:59:00Z', now)).toBe('1 minute ago');
    expect(relativeTime('2026-12-16T10:00:00Z', now)).toBe('2 hours ago');
    expect(relativeTime('2026-12-15T10:00:00Z', now)).toBe('yesterday');
    expect(relativeTime('2026-12-01T10:00:00Z', now)).toBe('1 Dec');
    expect(relativeTime('2025-12-01T10:00:00Z', now)).toBe('1 Dec 2025');
  });

  it('guesses imports from file names', () => {
    expect(guessImport('de.pkg')).toEqual({ language: 'de', name: 'German' });
    expect(guessImport('family_edition.pkg')).toEqual({ language: '', name: 'Family edition' });
    expect(guessImport('.pkg')).toEqual({ language: '', name: 'Imported pack' });
  });
});
