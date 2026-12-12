import { describe, expect, test } from 'vite-plus/test';
import { resolution } from './resolution';

describe('resolution', () => {
  test('names the usual sizes', () => {
    expect(resolution(1920, 1080)).toBe('1080p');
    expect(resolution(1280, 720)).toBe('720p');
    expect(resolution(854, 480)).toBe('480p');
    expect(resolution(3840, 2160)).toBe('4K');
  });
  test('reads letterboxed and narrow pictures by their width', () => {
    expect(resolution(1920, 800)).toBe('1080p');
    expect(resolution(1440, 1080)).toBe('1080p');
    expect(resolution(1920, 1036)).toBe('1080p');
  });
  test('says nothing below 360p or before probing', () => {
    expect(resolution(320, 240)).toBe('');
    expect(resolution(0, 0)).toBe('');
  });
});
