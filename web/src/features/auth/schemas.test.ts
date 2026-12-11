import { describe, expect, it } from 'vite-plus/test';
import { safeRedirect } from './redirect';
import { firstError, passwordSchema, usernameSchema } from './schemas';

describe('safeRedirect', () => {
  it('keeps same-site paths only', () => {
    expect(safeRedirect('/admin/users')).toBe('/admin/users');
    expect(safeRedirect(undefined)).toBe('/');
    expect(safeRedirect('https://evil.example')).toBe('/');
    expect(safeRedirect('//evil.example')).toBe('/');
    expect(safeRedirect('/\\evil.example')).toBe('/');
  });
});

describe('passwordSchema', () => {
  it('counts characters, not bytes', () => {
    expect(passwordSchema.safeParse('十二個中文字也算十二個字吧').success).toBe(true);
    expect(passwordSchema.safeParse('short').success).toBe(false);
  });
});

describe('usernameSchema', () => {
  it('matches the server rule', () => {
    expect(usernameSchema.safeParse('mei_c').success).toBe(true);
    expect(usernameSchema.safeParse('ab').success).toBe(false);
    expect(usernameSchema.safeParse('has space').success).toBe(false);
  });
});

describe('firstError', () => {
  it('reads strings and issue objects', () => {
    expect(firstError([undefined, { message: 'x' }])).toBe('x');
    expect(firstError(['y'])).toBe('y');
    expect(firstError([])).toBeUndefined();
  });
});
