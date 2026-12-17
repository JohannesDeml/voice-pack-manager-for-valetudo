import { describe, expect, it } from 'vitest';
import { baseName, checkDraggedTypes, checkFileType, matchFiles } from './replace';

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

describe('checkDraggedTypes', () => {
  it('accepts audio and video with sound', () => {
    expect(checkFileType('audio/mpeg')).toBe('ok');
    expect(checkFileType('audio/x-wav')).toBe('ok');
    expect(checkFileType('video/mp4')).toBe('ok');
    expect(checkFileType('Audio/Ogg; codecs=opus')).toBe('ok');
  });
  it('rejects other types and leaves missing ones open', () => {
    expect(checkFileType('image/png')).toBe('bad');
    expect(checkFileType('text/plain')).toBe('bad');
    expect(checkFileType('')).toBe('unknown');
  });
  it('takes the best of several files, or only the first', () => {
    expect(checkDraggedTypes(['image/png', 'audio/mpeg'])).toBe('ok');
    expect(checkDraggedTypes(['image/png', 'audio/mpeg'], true)).toBe('bad');
    expect(checkDraggedTypes(['image/png', ''])).toBe('unknown');
    expect(checkDraggedTypes([])).toBe('unknown');
  });
});
