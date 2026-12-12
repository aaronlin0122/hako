import type { Playback } from '@/api/client';

/** A stretch of an episode: its opening or its ending. */
export type Span = NonNullable<Playback['opening']>;

/** Whether `time` is in the span, short of its last second. */
export function within(span: Span | undefined, time: number): boolean {
  return span !== undefined && time >= span.start && time < span.end - 1;
}
