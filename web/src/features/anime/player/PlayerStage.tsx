import {
  BufferingIndicator,
  Container,
  Controls,
  FullscreenButton,
  Gesture,
  Hotkey,
  I18nProvider,
  MuteButton,
  PiPButton,
  PlayButton,
  Slider,
  Time,
  TimeSlider,
  VolumeSlider,
} from '@videojs/react';
import '@videojs/react/i18n/locales/zh-TW/register';
import { HlsJsVideo } from '@videojs/react/media/hlsjs-video';
import { Video, VideoPlayer } from '@videojs/react/video';
import { useEffect, useMemo, useRef, useState, type SyntheticEvent } from 'react';
import type { Playback } from '@/api/client';
import { SettingsMenu, SUBTITLES_OFF } from './SettingsMenu';
import {
  applyPreferences,
  autoSkipOpening,
  preferredAudio,
  preferredSubtitle,
  saveAutoSkip,
  savePreferences,
  saveAudio,
  saveSubtitle,
} from './preferences';
import { NativeSubtitles } from './NativeSubtitles';
import { SubtitleLayer } from './SubtitleLayer';
import { m } from '@/paraglide/messages';
import { audioLabel, subtitleLabel } from './tracks';

type PlayerStageProps = {
  episodeId: number;
  playback: Playback;
  /** Where to start, in seconds. */
  startAt: number;
  /** Goes to the next episode; absent on the last one. */
  onNext?: () => void;
  /** Goes to the previous episode; absent on the first one. */
  onPrevious?: () => void;
  onProgress: (video: HTMLVideoElement) => void;
  onPause: () => void;
  onEnded: () => void;
};

// Most TV anime open with a 90-second song; 85 seconds lands just after it
// on most shows without eating the first line. Used when the file has no
// chapter for the opening.
const SKIP_OPENING = 85;
// Openings start within the first few minutes, after a cold open at most;
// past this the unmarked skip is not offered.
const OPENING_WINDOW = 5 * 60;

type Span = NonNullable<Playback['opening']>;

/** Whether `time` is in the opening, short of its last second. */
function within(span: Span | undefined, time: number): boolean {
  return span !== undefined && time >= span.start && time < span.end - 1;
}

/** Jumps past the opening while it plays, otherwise forward by SKIP_OPENING. */
function skipOpening(video: HTMLVideoElement | null, opening: Span | undefined) {
  if (!video) return;
  video.currentTime = within(opening, video.currentTime)
    ? opening!.end
    : Math.min(video.currentTime + SKIP_OPENING, video.duration || Infinity);
}

/** Whether a key press belongs to a field or a shortcut of the browser. */
function typing(e: KeyboardEvent): boolean {
  const t = e.target;
  return (
    e.ctrlKey ||
    e.metaKey ||
    e.altKey ||
    (t instanceof HTMLElement && (t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName)))
  );
}

// hls.js assumes 500 kbps until it has measured; friends watch over the LAN
// or Tailscale, so start high and let it step down when the link is slow.
const START_ESTIMATE = 8_000_000;

const button = 'grid size-10 cursor-pointer place-items-center rounded-md hover:bg-on-scrim/10';
/** A button over the picture, above the controls: skip the opening, or the next episode at the ending. */
const overlayButton =
  'absolute right-4 bottom-24 cursor-pointer rounded-md border border-on-scrim/30 bg-scrim/60 px-4 py-2 text-sm font-semibold text-player-fg backdrop-blur hover:bg-scrim/80';

/** The video with its subtitles and controls. Mount one per episode. */
export function PlayerStage({
  episodeId,
  playback,
  startAt,
  onNext,
  onPrevious,
  onProgress,
  onPause,
  onEnded,
}: PlayerStageProps) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const [subtitle, setSubtitle] = useState(() => preferredSubtitle(playback.subtitles) ?? SUBTITLES_OFF);
  const [audio, setAudio] = useState(() => preferredAudio(playback.audio, playback.defaultAudio));
  const subtitleTrack = playback.subtitles.find((t) => t.id === subtitle);
  const [subtitleDelay, setSubtitleDelay] = useState(0);
  // Switching audio reloads the stream: resume where it was.
  const seekTo = useRef(startAt);
  const [error, setError] = useState<string>();
  const opening = playback.opening;
  const ending = playback.ending;
  const [inOpening, setInOpening] = useState(false);
  const [early, setEarly] = useState(startAt < OPENING_WINDOW);
  const [inEnding, setInEnding] = useState(false);
  const [autoSkip, setAutoSkip] = useState(autoSkipOpening);
  // Skipped once per episode, so a viewer who goes back to it can watch it.
  const autoSkipped = useRef(false);

  useEffect(() => {
    // A phone turns the picture sideways in full screen, as video apps do.
    // Only some browsers allow it (Android yes, iOS no); others stay as held.
    const orientation = screen.orientation as ScreenOrientation & {
      lock?: (o: 'landscape') => Promise<void>;
    };
    const onFullscreen = () => {
      if (!matchMedia('(pointer: coarse)').matches || !orientation?.lock) return;
      if (document.fullscreenElement) orientation.lock('landscape').catch(() => {});
      else orientation.unlock();
    };
    document.addEventListener('fullscreenchange', onFullscreen);
    return () => document.removeEventListener('fullscreenchange', onFullscreen);
  }, []);

  useEffect(() => {
    // Chrome turns a playing video into picture-in-picture by itself when
    // the viewer switches tab or app, for a page that handles this action.
    // Other browsers do not know it and throw: they keep their own ways.
    if (!('mediaSession' in navigator)) return;
    const action = 'enterpictureinpicture' as MediaSessionAction;
    try {
      navigator.mediaSession.setActionHandler(action, () => {
        videoRef.current?.requestPictureInPicture().catch(() => {
          // Refused (no video data yet, or turned off): it stays in the tab.
        });
      });
    } catch {
      return;
    }
    return () => navigator.mediaSession.setActionHandler(action, null);
  }, []);

  useEffect(() => {
    // S skips the opening, N and P go to the next and previous episode. A
    // held key repeats, and N would then skip episode after episode.
    const onKey = (e: KeyboardEvent) => {
      if (typing(e) || e.repeat) return;
      if (e.key === 's' || e.key === 'S') {
        e.preventDefault();
        skipOpening(videoRef.current, opening);
      } else if ((e.key === 'n' || e.key === 'N') && onNext) {
        e.preventDefault();
        onNext();
      } else if ((e.key === 'p' || e.key === 'P') && onPrevious) {
        e.preventDefault();
        onPrevious();
      }
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [opening, onNext, onPrevious]);

  const base = `/api/anime/episodes/${episodeId}`;
  const source = useMemo(
    () => ({
      src: `${base}/hls/master.m3u8?audio=${audio}`,
      engine: { hlsJs: { abrEwmaDefaultEstimate: START_ESTIMATE } },
    }),
    [base, audio],
  );
  const media = {
    ref: videoRef,
    autoPlay: true,
    playsInline: true,
    className: 'size-full',
    onLoadedMetadata: (e: SyntheticEvent<HTMLVideoElement>) => {
      applyPreferences(e.currentTarget);
      if (seekTo.current > 0) e.currentTarget.currentTime = seekTo.current;
      seekTo.current = 0;
      onProgress(e.currentTarget);
    },
    onTimeUpdate: (e: SyntheticEvent<HTMLVideoElement>) => {
      if (autoSkip && !autoSkipped.current && within(opening, e.currentTarget.currentTime)) {
        autoSkipped.current = true;
        e.currentTarget.currentTime = opening!.end;
      }
      setInOpening(within(opening, e.currentTarget.currentTime));
      setEarly(e.currentTarget.currentTime < OPENING_WINDOW);
      setInEnding(within(ending, e.currentTarget.currentTime));
      onProgress(e.currentTarget);
    },
    onPause,
    onVolumeChange: (e: SyntheticEvent<HTMLVideoElement>) => savePreferences(e.currentTarget),
    onRateChange: (e: SyntheticEvent<HTMLVideoElement>) => savePreferences(e.currentTarget),
    onEnded: (e: SyntheticEvent<HTMLVideoElement>) => {
      onProgress(e.currentTarget);
      onEnded();
    },
    onError: () => setError(m.player_unreadable()),
  };
  const storyboard = playback.storyboard && (
    <track kind="metadata" label="thumbnails" src={`${base}/storyboard/storyboard.vtt`} default />
  );

  return (
    <I18nProvider locale="zh-TW">
      <VideoPlayer>
        <Container className="group/player relative aspect-video overflow-hidden rounded-lg bg-scrim data-[user-active=false]:cursor-none">
          {playback.mode === 'hls' ? (
            <HlsJsVideo {...media} source={source}>
              {storyboard}
            </HlsJsVideo>
          ) : (
            <Video {...media} src={`${base}/video`}>
              {storyboard}
            </Video>
          )}
          <SubtitleLayer
            video={videoRef}
            episodeId={episodeId}
            track={subtitle === SUBTITLES_OFF ? null : subtitle}
            fonts={playback.fonts}
            delay={subtitleDelay}
          />
          <NativeSubtitles
            video={videoRef}
            episodeId={episodeId}
            track={subtitle === SUBTITLES_OFF ? null : subtitle}
            label={subtitleTrack ? subtitleLabel(subtitleTrack) : ''}
            delay={subtitleDelay}
          />
          <BufferingIndicator className="pointer-events-none absolute inset-0 hidden place-items-center data-[visible]:grid">
            <span className="size-10 animate-spin rounded-full border-4 border-on-scrim/25 border-t-player-fg" />
          </BufferingIndicator>
          {inOpening && (
            <button type="button" onClick={() => skipOpening(videoRef.current, opening)} className={overlayButton}>
              {m.player_skip_intro()} ›
            </button>
          )}
          {inEnding && onNext && (
            <button type="button" onClick={onNext} className={overlayButton}>
              {m.player_next()} ›
            </button>
          )}
          {error && (
            <div className="absolute inset-0 grid place-items-center bg-player-bg/90 p-8 text-center text-player-fg">
              {error}
            </div>
          )}

          <Controls.Root>
            <Controls.Content className="absolute inset-x-0 bottom-0 flex flex-col gap-2 bg-gradient-to-t from-scrim/75 to-transparent px-4 pt-7 pb-3 text-player-fg transition-opacity data-[visible=false]:pointer-events-none data-[visible=false]:opacity-0">
              <TimeSlider.Root className="group/slider relative flex h-4 cursor-pointer items-center">
                <TimeSlider.Track className="relative h-1 w-full overflow-hidden rounded-full bg-on-scrim/20 transition-[height] group-hover/slider:h-1.5">
                  <TimeSlider.Buffer className="absolute inset-y-0 left-0 w-(--media-slider-buffer) bg-on-scrim/30" />
                  <TimeSlider.Fill className="absolute inset-y-0 left-0 w-(--media-slider-fill) bg-player-accent" />
                </TimeSlider.Track>
                <TimeSlider.Thumb className="absolute left-(--media-slider-fill) size-3 -translate-x-1/2 rounded-full bg-player-accent opacity-0 group-hover/slider:opacity-100" />
                {playback.storyboard && (
                  <Slider.Thumbnail.Root className="pointer-events-none absolute bottom-6 left-(--media-slider-pointer) hidden -translate-x-1/2 overflow-hidden rounded border border-on-scrim/20 group-hover/slider:block">
                    <Slider.Thumbnail.Image />
                  </Slider.Thumbnail.Root>
                )}
              </TimeSlider.Root>
              <Controls.Group className="flex items-center gap-1.5">
                {onPrevious && (
                  <button
                    type="button"
                    onClick={onPrevious}
                    aria-label={m.player_previous()}
                    className={`${button} max-[380px]:hidden`}
                  >
                    <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden>
                      <path d="M19 4L8 12l11 8zM4 5h3v14H4z" />
                    </svg>
                  </button>
                )}
                <PlayButton
                  className={button}
                  render={(props, state) => (
                    <button {...props} aria-label={state.paused ? m.player_play() : m.player_pause()}>
                      <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden>
                        {state.paused ? <path d="M7 4l13 8-13 8z" /> : <path d="M7 5h3v14H7zM14 5h3v14h-3z" />}
                      </svg>
                    </button>
                  )}
                />
                {onNext && (
                  <button type="button" onClick={onNext} aria-label={m.player_next()} className={button}>
                    <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden>
                      <path d="M5 4l11 8-11 8zM17 5h3v14h-3z" />
                    </svg>
                  </button>
                )}
                <div className="group/volume hidden items-center md:flex">
                  <MuteButton
                    className={button}
                    render={(props, state) => (
                      <button {...props} aria-label={state.muted ? m.player_unmute() : m.player_mute()}>
                        <svg
                          width="18"
                          height="18"
                          viewBox="0 0 24 24"
                          fill="none"
                          stroke="currentColor"
                          strokeWidth="2"
                          aria-hidden
                        >
                          <path d="M11 5 6 9H3v6h3l5 4z" fill="currentColor" />
                          {state.muted || state.volumeLevel === 'off' ? (
                            <path d="m16 9 5 6M21 9l-5 6" />
                          ) : (
                            <>
                              <path d="M15.5 8.5a5 5 0 0 1 0 7" />
                              {state.volumeLevel === 'high' && <path d="M18.5 5.5a9 9 0 0 1 0 13" />}
                            </>
                          )}
                        </svg>
                      </button>
                    )}
                  />
                  <VolumeSlider.Root
                    aria-label={m.player_volume()}
                    className="relative flex h-4 w-0 cursor-pointer items-center opacity-0 transition-all group-focus-within/volume:mr-2 group-focus-within/volume:w-20 group-focus-within/volume:opacity-100 group-hover/volume:mr-2 group-hover/volume:w-20 group-hover/volume:opacity-100"
                  >
                    <VolumeSlider.Track className="relative h-1 w-full overflow-hidden rounded-full bg-on-scrim/20">
                      <VolumeSlider.Fill className="absolute inset-y-0 left-0 w-(--media-slider-fill) bg-player-fg" />
                    </VolumeSlider.Track>
                    <VolumeSlider.Thumb className="absolute left-(--media-slider-fill) size-3 -translate-x-1/2 rounded-full bg-player-fg" />
                  </VolumeSlider.Root>
                </div>
                {/* The narrowest phones have room for where it is, not how long. */}
                <span className="ml-1 whitespace-nowrap tabular-nums">
                  <Time.Value type="current" />
                  <span className="max-[380px]:hidden">
                    {' / '}
                    <Time.Value type="duration" />
                  </span>
                </span>
                <span className="flex-1" />
                {/* With the opening marked, the button over the picture skips it.
                    Without, a guess is offered only while an opening may still come. */}
                {!opening && early && (
                  <button
                    type="button"
                    onClick={() => skipOpening(videoRef.current, opening)}
                    className="h-8 shrink-0 cursor-pointer rounded-full border border-on-scrim/25 px-3 text-sm whitespace-nowrap hover:bg-on-scrim/10"
                    title={m.player_skip_opening({ seconds: SKIP_OPENING })}
                  >
                    {m.player_skip_intro()}
                  </button>
                )}
                <SettingsMenu
                  subtitles={playback.subtitles.map((s) => ({ value: s.id, label: subtitleLabel(s) }))}
                  subtitle={subtitle}
                  onSubtitle={(id) => {
                    setSubtitle(id);
                    saveSubtitle(playback.subtitles.find((t) => t.id === id) ?? null);
                  }}
                  subtitleDelay={subtitleDelay}
                  onSubtitleDelay={setSubtitleDelay}
                  audio={playback.audio.map((a) => ({ value: String(a.index), label: audioLabel(a) }))}
                  audioValue={String(audio)}
                  onAudio={(value) => {
                    seekTo.current = videoRef.current?.currentTime ?? 0;
                    setAudio(Number(value));
                    saveAudio(playback.audio.find((a) => a.index === Number(value)));
                  }}
                  autoSkip={opening ? autoSkip : undefined}
                  onAutoSkip={(on) => {
                    setAutoSkip(on);
                    saveAutoSkip(on);
                  }}
                />
                {/* Only where the browser offers it: not in an iPhone home-screen app. */}
                <PiPButton className={button} aria-label={m.player_pip()}>
                  <svg
                    width="18"
                    height="18"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="2"
                    aria-hidden
                  >
                    <rect x="3" y="5" width="18" height="14" rx="2" />
                    <rect x="12" y="12" width="7" height="5" rx="1" fill="currentColor" />
                  </svg>
                </PiPButton>
                <FullscreenButton className={button} aria-label={m.player_fullscreen()}>
                  <svg
                    width="18"
                    height="18"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="2"
                    aria-hidden
                  >
                    <path d="M4 9V4h5M15 4h5v5M20 15v5h-5M9 20H4v-5" />
                  </svg>
                </FullscreenButton>
              </Controls.Group>
            </Controls.Content>
          </Controls.Root>

          {/* A click pauses and a double click goes full screen; on a phone a tap
              shows the controls and a double tap on either side skips 10 seconds. */}
          <Gesture type="tap" pointer="mouse" action="togglePaused" />
          <Gesture type="doubletap" pointer="mouse" action="toggleFullscreen" />
          <Gesture type="tap" pointer="touch" action="toggleControls" />
          <Gesture type="doubletap" pointer="touch" region="left" action="seekStep" value={-10} />
          <Gesture type="doubletap" pointer="touch" region="center" action="togglePaused" />
          <Gesture type="doubletap" pointer="touch" region="right" action="seekStep" value={10} />
          <Hotkey keys="Space" action="togglePaused" target="document" />
          <Hotkey keys="k" action="togglePaused" target="document" />
          <Hotkey keys="ArrowLeft" action="seekStep" value={-10} target="document" />
          <Hotkey keys="ArrowRight" action="seekStep" value={10} target="document" />
          <Hotkey keys="ArrowUp" action="volumeStep" value={0.1} target="document" />
          <Hotkey keys="ArrowDown" action="volumeStep" value={-0.1} target="document" />
          <Hotkey keys="m" action="toggleMuted" target="document" />
          <Hotkey keys="f" action="toggleFullscreen" target="document" />
        </Container>
      </VideoPlayer>
    </I18nProvider>
  );
}
