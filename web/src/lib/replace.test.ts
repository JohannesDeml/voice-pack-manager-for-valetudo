import { describe, expect, it } from 'vitest';
import { baseName, matchFiles } from './replace';

describe('baseName', () => {
  it('drops folders and the extension and lowercases', () => {
    expect(baseName('No_Power.MP3')).toBe('no_power');
    expect(baseName('a/b\\clean_finish.wav')).toBe('clean_finish');
    expect(baseName('.hidden')).toBe('.hidden');
    expect(baseName('archive.tar.gz')).toBe('archive.tar');
  });
});

describe('matchFiles', () => {
  it('pairs files with sounds of the same base name', () => {
    const sounds = [{ name: 'no_power.wav' }, { name: 'start.wav' }];
    const files = [{ name: 'Start.m4a' }, { name: 'other.wav' }];
    const r = matchFiles(files, sounds);
    expect(r.matched).toEqual([[{ name: 'Start.m4a' }, { name: 'start.wav' }]]);
    expect(r.unmatched).toEqual([{ name: 'other.wav' }]);
  });
});
