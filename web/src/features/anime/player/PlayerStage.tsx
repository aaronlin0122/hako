import { cn } from 'cn';
import {
  Maximize,
  Pause,
  PictureInPicture2,
  Play,
  RotateCcw,
  SkipBack,
  SkipForward,
  Volume1,
  Volume2,
  VolumeX,
} from 'lucide-react';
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
import { useEffect, useMemo, useRef, useState, type ReactNode, type SyntheticEvent } from 'react';
import type { Playback } from '@/api/client';
import { Button } from '@/components/ui/button';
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
  /** Shown over the picture when the last episode ends, beside a button to watch it again. */
  finale?: ReactNode;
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

/** The player's clock: "1:05" or "1:02:05". */
function clock(seconds: number): string {
  const t = Math.max(0, Math.floor(seconds));
  const h = Math.floor(t / 3600);
  const min = Math.floor((t % 3600) / 60);
  const sec = String(t % 60).padStart(2, '0');
  return h > 0 ? `${h}:${String(min).padStart(2, '0')}:${sec}` : `${min}:${sec}`;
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
  'absolute right-4 bottom-24 h-auto rounded-md border-on-scrim/30 bg-scrim/60 px-4 py-2 text-sm font-semibold text-player-fg backdrop-blur hover:bg-scrim/80 hover:text-player-fg';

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
  finale,
}: PlayerStageProps) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const [subtitle, setSubtitle] = useState(() => preferredSubtitle(playback.subtitles) ?? SUBTITLES_OFF);
  const [audio, setAudio] = useState(() => preferredAudio(playback.audio, playback.defaultAudio));
  const subtitleTrack = playback.subtitles.find((t) => t.id === subtitle);
  const [subtitleDelay, setSubtitleDelay] = useState(0);
  // Switching audio reloads the stream: resume where it was.
  const seekTo = useRef(startAt);
  const [error, setError] = useState<string>();
  const [over, setOver] = useState(false);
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
      setOver(!onNext);
      onEnded();
    },
    onPlay: () => setOver(false),
    onError: () => setError(m.player_unreadable()),
  };
  const storyboard = playback.storyboard && (
    <track kind="metadata" label="thumbnails" src={`${base}/storyboard/storyboard.vtt`} default />
  );

  return (
    <I18nProvider locale="zh-TW">
      <VideoPlayer>
        <Container className="group/player relative aspect-video overflow-hidden bg-scrim not-data-controls-visible:cursor-none">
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
            <Button variant="outline" onClick={() => skipOpening(videoRef.current, opening)} className={overlayButton}>
              {m.player_skip_intro()} ›
            </Button>
          )}
          {inEnding && onNext && (
            <Button variant="outline" onClick={onNext} className={overlayButton}>
              {m.player_next()} ›
            </Button>
          )}
          {over && finale && (
            <div className="absolute inset-0 flex flex-col items-center justify-center gap-5 bg-scrim/80 p-8 text-center text-player-fg">
              {finale}
              <Button
                variant="outline"
                onClick={() => {
                  if (!videoRef.current) return;
                  videoRef.current.currentTime = 0;
                  void videoRef.current.play();
                }}
                className="border-on-scrim/30 bg-transparent text-player-fg hover:bg-on-scrim/10 hover:text-player-fg"
              >
                <RotateCcw size={16} />
                {m.player_replay()}
              </Button>
            </div>
          )}
          {error && (
            <div className="absolute inset-0 grid place-items-center bg-player-bg/90 p-8 text-center text-player-fg">
              {error}
            </div>
          )}

          <Controls.Root>
            <Controls.Content className="absolute inset-x-0 bottom-0 flex flex-col gap-2 bg-gradient-to-t from-scrim/75 to-transparent px-4 pt-7 pb-3 text-player-fg transition-opacity not-data-visible:pointer-events-none not-data-visible:opacity-0">
              <TimeSlider.Root className="group/slider relative flex h-4 cursor-pointer items-center">
                <TimeSlider.Track className="relative h-1 w-full overflow-hidden rounded-full bg-on-scrim/20 transition-[height] group-hover/slider:h-1.5">
                  <TimeSlider.Buffer className="absolute inset-y-0 left-0 w-(--media-slider-buffer) bg-on-scrim/30" />
                  <TimeSlider.Fill className="absolute inset-y-0 left-0 w-(--media-slider-fill) bg-player-accent" />
                  {/* Breaks at the ends of the opening and the ending, as between chapters. */}
                  {[opening?.start, opening?.end, ending?.start, ending?.end]
                    .filter((t): t is number => t !== undefined && t > 0 && t < playback.duration)
                    .map((t) => (
                      <span
                        key={t}
                        className="absolute inset-y-0 w-0.5 -translate-x-1/2 bg-scrim"
                        style={{ left: `${(t / playback.duration) * 100}%` }}
                      />
                    ))}
                </TimeSlider.Track>
                <TimeSlider.Thumb className="absolute left-(--media-slider-fill) size-3 -translate-x-1/2 rounded-full bg-player-accent opacity-0 group-hover/slider:opacity-100" />
                {/* What is at the pointer: the frame, when there is a storyboard, over its time. Held
                    half its width from each end so the player does not clip it. */}
                <div
                  className={cn(
                    'pointer-events-none absolute bottom-6 hidden -translate-x-1/2 flex-col items-center gap-1 group-hover/slider:flex',
                    playback.storyboard
                      ? 'left-[clamp(5rem,var(--media-slider-pointer),calc(100%_-_5rem))] md:left-[clamp(6.5rem,var(--media-slider-pointer),calc(100%_-_6.5rem))]'
                      : 'left-[clamp(1.75rem,var(--media-slider-pointer),calc(100%_-_1.75rem))]',
                  )}
                >
                  {playback.storyboard && (
                    <Slider.Thumbnail.Root className="max-w-40 overflow-hidden rounded border border-on-scrim/20 md:max-w-52">
                      <Slider.Thumbnail.Image />
                    </Slider.Thumbnail.Root>
                  )}
                  <TimeSlider.Value
                    type="pointer"
                    format={(t) =>
                      within(opening, t)
                        ? `${clock(t)} · ${m.player_opening()}`
                        : within(ending, t)
                          ? `${clock(t)} · ${m.player_ending()}`
                          : clock(t)
                    }
                    className="rounded bg-scrim/80 px-1.5 py-0.5 text-[12px] text-player-fg tabular-nums"
                  />
                </div>
              </TimeSlider.Root>
              <Controls.Group className="flex items-center gap-1.5">
                {/* A phone has the previous episode under the video instead. */}
                {onPrevious && (
                  <button
                    type="button"
                    onClick={onPrevious}
                    aria-label={m.player_previous()}
                    className={`${button} max-sm:hidden`}
                  >
                    <SkipBack size={18} fill="currentColor" aria-hidden />
                  </button>
                )}
                <PlayButton
                  className={button}
                  render={(props, state) => (
                    <button {...props} aria-label={state.paused ? m.player_play() : m.player_pause()}>
                      {state.paused ? (
                        <Play size={18} fill="currentColor" aria-hidden />
                      ) : (
                        <Pause size={18} fill="currentColor" aria-hidden />
                      )}
                    </button>
                  )}
                />
                {onNext && (
                  <button type="button" onClick={onNext} aria-label={m.player_next()} className={button}>
                    <SkipForward size={18} fill="currentColor" aria-hidden />
                  </button>
                )}
                <div className="group/volume hidden items-center md:flex">
                  <MuteButton
                    className={button}
                    render={(props, state) => (
                      <button {...props} aria-label={state.muted ? m.player_unmute() : m.player_mute()}>
                        {state.muted || state.volumeLevel === 'off' ? (
                          <VolumeX size={18} aria-hidden />
                        ) : state.volumeLevel === 'high' ? (
                          <Volume2 size={18} aria-hidden />
                        ) : (
                          <Volume1 size={18} aria-hidden />
                        )}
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
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => skipOpening(videoRef.current, opening)}
                    className="shrink-0 border-on-scrim/25 bg-transparent text-sm text-player-fg hover:bg-on-scrim/10 hover:text-player-fg max-sm:px-2.5 max-sm:text-[13px]"
                    title={m.player_skip_opening({ seconds: SKIP_OPENING })}
                  >
                    {m.player_skip_intro()}
                  </Button>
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
                  <PictureInPicture2 size={18} aria-hidden />
                </PiPButton>
                <FullscreenButton className={button} aria-label={m.player_fullscreen()}>
                  <Maximize size={18} aria-hidden />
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
