import { describe, expect, it } from 'vite-plus/test';
import { keyStep, spreadOf, spreads, tapStep } from './layout';

const tall = { w: 100, h: 150 };
const broad = { w: 200, h: 150 };

describe('spreads', () => {
  it('shows one page at a time, or each page alone in a column', () => {
    expect(spreads([tall, tall, tall], 'single')).toEqual([[0], [1], [2]]);
    expect(spreads([tall, tall], 'scroll')).toEqual([[0], [1]]);
  });
  it('pairs pages after the cover', () => {
    expect(spreads([tall, tall, tall, tall, tall], 'double')).toEqual([[0], [1, 2], [3, 4]]);
    expect(spreads([tall, tall, tall, tall], 'double')).toEqual([[0], [1, 2], [3]]);
  });
  it('leaves a wide page, and the page before it, alone', () => {
    expect(spreads([tall, tall, broad, tall, tall], 'double')).toEqual([[0], [1], [2], [3, 4]]);
  });
});

describe('spreadOf', () => {
  const groups = [[0], [1, 2], [3]];
  it('finds the spread holding a page', () => {
    expect(spreadOf(groups, 2)).toBe(1);
    expect(spreadOf(groups, 3)).toBe(2);
  });
  it('falls back to the last spread', () => {
    expect(spreadOf(groups, 9)).toBe(2);
  });
});

describe('turning pages', () => {
  it('turns forward to the left when reading right to left', () => {
    expect(keyStep('ArrowLeft', 'rtl')).toBe(1);
    expect(keyStep('ArrowLeft', 'ltr')).toBe(-1);
    expect(keyStep(' ', 'rtl')).toBe(1);
    expect(keyStep('a', 'rtl')).toBe(0);
    expect(tapStep(0.1, 'rtl')).toBe(1);
    expect(tapStep(0.9, 'rtl')).toBe(-1);
    expect(tapStep(0.9, 'ltr')).toBe(1);
    expect(tapStep(0.5, 'ltr')).toBe(0);
  });
});
