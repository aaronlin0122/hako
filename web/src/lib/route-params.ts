import { notFound } from '@tanstack/react-router';

/**
 * An id from an address, such as the 12 in /works/12. Anything but a
 * positive whole number is an address no page answers.
 */
export function idParam(value: string): number {
  const id = Number(value);
  if (!Number.isSafeInteger(id) || id <= 0) throw notFound();
  return id;
}
