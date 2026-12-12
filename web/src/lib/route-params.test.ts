import { isNotFound } from '@tanstack/react-router';
import { describe, expect, test } from 'vite-plus/test';
import { idParam, oneOf, searchOf, text, wholeNumber } from './route-params';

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

describe('searchOf', () => {
  const read = searchOf({ show: oneOf('a', 'b'), q: text, t: wholeNumber(0), user: wholeNumber(1) });

  test('keeps the values that fit', () => {
    expect(read({ show: 'b', q: 'x', t: 0, user: 3 })).toEqual({ show: 'b', q: 'x', t: 0, user: 3 });
  });

  test('drops what does not fit, as if the address left it out', () => {
    const none = { show: undefined, q: undefined, t: undefined, user: undefined };
    expect(read({ show: 'c', q: 5, t: -1, user: 0, other: 'y' })).toStrictEqual(none);
    expect(read({ t: 1.5, user: '3' })).toStrictEqual(none);
  });
});
