import { describe, expect, it } from 'vite-plus/test';
import { errorMessage, isUnreached } from './client';
import { m } from '@/paraglide/messages';

describe('isUnreached', () => {
  it('counts a failed fetch or module load in each browser', () => {
    for (const message of [
      'Failed to fetch',
      'Load failed',
      'NetworkError when attempting to fetch resource.',
      'Importing a module script failed.',
      'Failed to fetch dynamically imported module: /assets/x.js',
    ]) {
      expect(isUnreached(new TypeError(message)), message).toBe(true);
    }
  });
  it('leaves a fault in the page to show as one', () => {
    const fault = new TypeError("undefined is not an object (evaluating 'a.b')");
    expect(isUnreached(fault)).toBe(false);
    expect(errorMessage(fault)).toBe(fault.message);
    expect(errorMessage(new TypeError('Load failed'))).toBe(m.api_unreachable());
  });
});
