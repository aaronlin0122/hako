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

/** Reads one value of an address's search, or undefined where it does not fit. */
type Field<T> = (value: unknown) => T | undefined;

/** A search value that is one of these words. */
export function oneOf<const T extends string>(...words: T[]): Field<T> {
  return (v) => ((words as unknown[]).includes(v) ? (v as T) : undefined);
}

/** A search value that is text. */
export const text: Field<string> = (v) => (typeof v === 'string' ? v : undefined);

/** A search value that is true; anything else is left out. */
export const flag: Field<true> = (v) => (v === true ? true : undefined);

/** A search value that is a whole number of at least least. */
export function wholeNumber(least: number): Field<number> {
  return (v) => (Number.isSafeInteger(v) && (v as number) >= least ? (v as number) : undefined);
}

/**
 * A page's validateSearch from a reader per value. A value that does not
 * fit is dropped, as if the address had left it out, rather than failing
 * the page.
 */
export function searchOf<S extends Record<string, Field<unknown>>>(fields: S) {
  type Search = { [K in keyof S]?: S[K] extends Field<infer T> ? T : never };
  return (search: Record<string, unknown>): Search => {
    const out: Record<string, unknown> = {};
    // Every key, undefined where it does not fit: the router keeps a key
    // left out at its value in the address.
    for (const [key, read] of Object.entries(fields)) out[key] = read(search[key]);
    return out as Search;
  };
}
