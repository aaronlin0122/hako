import { z } from 'zod';
import { charCount } from '@/lib/text';
import { m } from '@/paraglide/messages';

// Mirrors the server's rules in internal/auth so mistakes show before submitting.
export const MIN_PASSWORD = 12;

export const usernameSchema = z
  .string()
  .trim()
  .regex(/^[a-zA-Z0-9_]{3,32}$/, m.schema_username());

export const displayNameSchema = z
  .string()
  .trim()
  .min(1, m.schema_display_name_required())
  .refine((s) => charCount(s) <= 40, m.schema_display_name_long());

export const passwordSchema = z
  .string()
  .refine((s) => charCount(s) >= MIN_PASSWORD, m.schema_password_short({ min: MIN_PASSWORD }))
  .refine((s) => charCount(s) <= 256, m.schema_password_long());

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
