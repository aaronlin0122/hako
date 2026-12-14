import { describe, expect, it } from 'vite-plus/test';
import { keywordFromPath } from './keyword';

describe('keywordFromPath', () => {
  it('keeps the title of a release name', () => {
    expect(keywordFromPath('D:\\Library\\anime\\[Sub] 葬送的芙莉蓮 [1080p][CHT]')).toBe('葬送的芙莉蓮');
    expect(keywordFromPath('/lib/anime/【字幕組】藥師少女的獨語 (1080p HEVC)')).toBe('藥師少女的獨語');
    expect(keywordFromPath('/lib/anime/孤獨搖滾 (2022)')).toBe('孤獨搖滾 (2022)');
  });

  it('drops the episode number of a single file', () => {
    expect(keywordFromPath('/lib/anime/[Group] Frieren - 01 [WEB 1080p].mkv')).toBe('Frieren');
    expect(keywordFromPath('E:\\dl\\間諜家家酒 第12話.mp4')).toBe('間諜家家酒');
    expect(keywordFromPath('E:\\dl\\Dungeon Meshi S01E03.mkv')).toBe('Dungeon Meshi');
  });

  it('finds a title that is in brackets', () => {
    expect(keywordFromPath('E:\\dl\\[Nekomoe kissaten][Seitokai ni mo Ana wa Aru!][01][1080p][JPSC].mp4')).toBe(
      'Seitokai ni mo Ana wa Aru!',
    );
    expect(keywordFromPath('E:\\dl\\[ANi] [我獨自升級][01-12][1080P][Baha][WEB-DL][AAC AVC][CHT]')).toBe('我獨自升級');
  });

  it('looks past a folder that only names a season or disc', () => {
    expect(keywordFromPath('D:\\Anime\\[Sub] 葬送的芙莉蓮 [1080p]\\Season 1')).toBe('葬送的芙莉蓮');
    expect(keywordFromPath('/lib/間諜家家酒/S02/')).toBe('間諜家家酒');
    expect(keywordFromPath('/lib/進擊的巨人/第3季')).toBe('進擊的巨人');
    expect(keywordFromPath('E:\\dl\\Dungeon Meshi\\Specials')).toBe('Dungeon Meshi');
    expect(keywordFromPath('Season 1')).toBe('Season 1');
  });
});
