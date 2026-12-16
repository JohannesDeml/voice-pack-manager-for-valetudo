// Formatting helpers for the UI. Plain functions, unit-tested.

/** 1.7 → "1.7 s" */
export function formatDuration(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return '–';
  return `${seconds < 10 ? seconds.toFixed(1) : Math.round(seconds)} s`;
}

/** 16000 → "16 kHz", 44100 → "44.1 kHz" */
export function formatRate(hz: number): string {
  const k = hz / 1000;
  return `${Number.isInteger(k) ? k : k.toFixed(1)} kHz`;
}

/** "de" → "German" (falls back to the code). */
export function languageName(code: string): string {
  try {
    return new Intl.DisplayNames(['en'], { type: 'language' }).of(code) ?? code;
  } catch {
    return code;
  }
}

/** A time in the past, relative to now: "just now", "5 minutes ago", "yesterday", "3 Dec". */
export function relativeTime(iso: string, now = new Date()): string {
  const then = new Date(iso);
  const s = (now.getTime() - then.getTime()) / 1000;
  if (!Number.isFinite(s)) return '';
  if (s < 60) return 'just now';
  if (s < 3600) return plural(Math.floor(s / 60), 'minute') + ' ago';
  if (s < 86400) return plural(Math.floor(s / 3600), 'hour') + ' ago';
  if (s < 2 * 86400) return 'yesterday';
  if (s < 7 * 86400) return plural(Math.floor(s / 86400), 'day') + ' ago';
  return then.toLocaleDateString('en-GB', {
    day: 'numeric',
    month: 'short',
    ...(then.getFullYear() !== now.getFullYear() && { year: 'numeric' }),
  });
}

function plural(n: number, word: string): string {
  return `${n} ${word}${n === 1 ? '' : 's'}`;
}

/** Guesses from a file name how to import it: "de.pkg" looks like an official pack. */
export function guessImport(fileName: string): { language: string; name: string } {
  const base = fileName.replace(/\.(pkg|pck)$/i, '');
  const lang = /^[a-z]{2,3}$/i.test(base) ? base.toLowerCase() : '';
  const name = lang ? languageName(lang) : base.replace(/[_-]+/g, ' ').trim();
  return { language: lang, name: name ? name[0].toUpperCase() + name.slice(1) : 'Imported pack' };
}
