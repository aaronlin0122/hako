import { describe, expect, it } from 'vite-plus/test';
import { keywordFromPath } from './keyword';

describe('keywordFromPath', () => {
  it('keeps the title of a release name', () => {
    expect(keywordFromPath('D:\\Library\\anime\\[Sub] 葬送的芙莉蓮 [1080p][CHT]')).toBe('葬送的芙莉蓮');
    expect(keywordFromPath('/lib/anime/【字幕組】藥師少女的獨語 (1080p HEVC)')).toBe('藥師少女的獨語');
    expect(keywordFromPath('/lib/anime/[Group] Frieren - 01 [WEB 1080p].mkv')).toBe('Frieren - 01');
    expect(keywordFromPath('/lib/anime/孤獨搖滾 (2022)')).toBe('孤獨搖滾 (2022)');
  });
});
