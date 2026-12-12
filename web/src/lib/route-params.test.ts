import { isNotFound } from '@tanstack/react-router';
import { describe, expect, test } from 'vite-plus/test';
import { idParam } from './route-params';

function thrown(value: string): unknown {
  try {
    idParam(value);
  } catch (e) {
    return e;
  }
  return undefined;
}

describe('idParam', () => {
  test('reads a positive whole number', () => {
    expect(idParam('12')).toBe(12);
  });
  test('treats anything else as missing', () => {
    for (const v of ['abc', '0', '-3', '1.5', '', '1e400']) {
      expect(isNotFound(thrown(v))).toBe(true);
    }
  });
});
