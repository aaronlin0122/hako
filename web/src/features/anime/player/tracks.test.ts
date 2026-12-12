import { describe, expect, test } from 'vite-plus/test';
import type { AudioTrack, SubtitleTrack } from '@/api/client';
import { audioLabel, subtitleLabel } from './tracks';

const sub = (over: Partial<SubtitleTrack>): SubtitleTrack => ({
  id: 's1',
  number: 1,
  title: '',
  language: '',
  script: '',
  converted: false,
  default: false,
  ...over,
});
const audio = (over: Partial<AudioTrack>) => ({ index: 0, number: 1, title: '', language: '', ...over }) as AudioTrack;

describe('track labels', () => {
  test('name subtitle files by their script', () => {
    expect(subtitleLabel(sub({ id: 'f0', script: 'traditional' }))).toBe('繁中（外掛）');
    expect(subtitleLabel(sub({ id: 'f1', script: 'simplified' }))).toBe('簡中（外掛）');
    expect(subtitleLabel(sub({ id: 'f0' }))).toBe('外掛字幕');
    expect(subtitleLabel(sub({ id: 'f2', number: 2 }))).toBe('外掛字幕 2');
    expect(subtitleLabel(sub({ id: 'f1t', script: 'traditional', converted: true }))).toBe('簡中（外掛） → 繁體');
    expect(subtitleLabel(sub({ id: 's3t', title: '简体中文', script: 'traditional', converted: true }))).toBe(
      '简体中文 → 繁體',
    );
  });
  test('name embedded tracks by title and language', () => {
    expect(subtitleLabel(sub({ title: 'Signs', language: 'en' }))).toBe('Signs（英文）');
    // A title that already says the language is not repeated.
    expect(subtitleLabel(sub({ title: '英文字幕', language: 'en' }))).toBe('英文字幕');
    expect(subtitleLabel(sub({ language: 'ja' }))).toBe('日文');
    expect(subtitleLabel(sub({ number: 3 }))).toBe('內嵌字幕 3');
    expect(subtitleLabel(sub({ language: 'not a language!' }))).toBe('內嵌字幕 1');
  });
  test('name audio tracks', () => {
    expect(audioLabel(audio({ language: 'ja' }))).toBe('日文');
    expect(audioLabel(audio({ number: 2 }))).toBe('音軌 2');
  });
});
