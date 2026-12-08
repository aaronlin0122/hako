import { z } from 'zod';
import { charCount } from '@/lib/text';

// Mirrors the server's rules in internal/auth so mistakes show before submitting.
export const MIN_PASSWORD = 12;

export const usernameSchema = z
  .string()
  .trim()
  .regex(/^[a-zA-Z0-9_]{3,32}$/, '帳號只能用 3 到 32 個英文字母、數字或底線');

export const displayNameSchema = z
  .string()
  .trim()
  .min(1, '請填顯示名稱')
  .refine((s) => charCount(s) <= 40, '顯示名稱最多 40 個字');

export const passwordSchema = z
  .string()
  .refine((s) => charCount(s) >= MIN_PASSWORD, `密碼至少要 ${MIN_PASSWORD} 個字`)
  .refine((s) => charCount(s) <= 256, '密碼最多 256 個字');

/** A same-site path to return to after login; anything else becomes "/". */
export function safeRedirect(target: string | undefined): string {
  if (!target || !target.startsWith('/') || target.startsWith('//') || target.startsWith('/\\')) return '/';
  return target;
}

/** The first message from a TanStack Form field's error list. */
export function firstError(errors: readonly unknown[]): string | undefined {
  for (const e of errors) {
    if (typeof e === 'string') return e;
    if (e && typeof e === 'object' && 'message' in e && typeof e.message === 'string') return e.message;
  }
  return undefined;
}
