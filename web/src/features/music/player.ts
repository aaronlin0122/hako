import { useSyncExternalStore } from 'react';
import type { MusicTrack } from '@/api/client';

/** What the music bar plays: a list of tracks and the one at index. */
type Music = {
  queue: MusicTrack[];
  /** -1 while closed. */
  index: number;
  /** The browser could not play the track at index. */
  failed: boolean;
};

let music: Music = { queue: [], index: -1, failed: false };
const listeners = new Set<() => void>();
/** The one <audio> the music bar keeps for the whole visit. */
let audio: HTMLAudioElement | null = null;

function set(next: Partial<Music>) {
  music = { ...music, ...next };
  for (const l of listeners) l();
}

/** Where a track plays from. */
export const audioURL = (id: number) => `/api/music/tracks/${id}/audio`;

/** The music bar hands over its <audio> once it is drawn. */
export function attachAudio(el: HTMLAudioElement | null) {
  audio = el;
}

/**
 * Plays queue from start. Called in the tap that asks: iOS lets an element
 * play only when a tap starts it.
 */
export function playQueue(queue: MusicTrack[], start = 0) {
  const track = queue[start];
  if (!track) return;
  set({ queue, index: start, failed: false });
  if (!audio) return;
  audio.src = audioURL(track.id);
  audio.play().catch(() => {
    // Refused or failed: the bar's error handler words a failure.
  });
}

/** Plays another track of the queue, or closes the bar past its end. */
export function playAt(index: number) {
  if (index < 0 || index >= music.queue.length) closeMusic();
  else playQueue(music.queue, index);
}

export function closeMusic() {
  if (audio) {
    audio.pause();
    audio.removeAttribute('src');
    audio.load();
  }
  set({ queue: [], index: -1, failed: false });
}

export function musicFailed() {
  set({ failed: true });
}

function subscribe(l: () => void) {
  listeners.add(l);
  return () => listeners.delete(l);
}

export function useMusic(): Music {
  return useSyncExternalStore(subscribe, () => music);
}

/** The track playing, if any. */
export function useNowPlaying(): MusicTrack | undefined {
  const { queue, index } = useMusic();
  return queue[index];
}
