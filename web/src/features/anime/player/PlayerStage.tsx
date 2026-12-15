import { SKIP_OPENING, skipPast, usePlayerKeys } from './keys';
import {
  enterSystemPlayer,
  playerFullscreenAvailable,
  presentedByBrowser,
  systemPlayerAvailable,
  useAutoPictureInPicture,
  useLandscapeFullscreen,
} from './device';
import { useMediaPosition } from '@/lib/media-session';
import {
  ChevronRight,
  Maximize,
  Minimize,
  Pause,
  PictureInPicture2,
  Play,
  RotateCcw,
  SkipBack,
  SkipForward,
  TvMinimalPlay,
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
  MediaError,
  MuteButton,
  PiPButton,
  PlayButton,
  Time,
  VolumeSlider,
} from '@videojs/react';
import '@videojs/react/i18n/locales/zh-TW/register';
import { HlsJsVideo } from '@videojs/react/media/hlsjs-video';
import { usePlayer, Video, VideoPlayer } from '@videojs/react/video';
import { useEffect, useMemo, useRef, useState, type ReactNode, type SyntheticEvent } from 'react';
import type { Playback } from '@/api/client';
import { Button } from '@/components/ui/button';
import { cn } from 'cn';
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
  saveSubtitleDelay,
  subtitleDelay as savedSubtitleDelay,
} from './preferences';
import { NativeSubtitles } from './NativeSubtitles';
import { SubtitleLayer } from './SubtitleLayer';
import { m } from '@/paraglide/messages';
import { audioLabel, subtitleLabel } from './tracks';
import { SeekBar } from './SeekBar';
import { EndCard, endCardPrimary, endCardSecondary } from './EndCard';
import { within } from './span';

type PlayerStageProps = {
  workId: number;
  /** Where the episode's files are: its video, stream, subtitles and previews. */
  base: string;
  /** Where the fonts attached to its video are. */
  fontBase: string;
  playback: Playback;
  /** Where to start, in seconds. */
  startAt: number;
  /** Goes to the next episode; absent on the last one. */
  onNext?: () => void;
  /** What the next episode is, shown while counting down to it. */
  nextLabel?: string;
  /** Goes to the previous episode; absent on the first one. */
  onPrevious?: () => void;
  /**
   * Where it has got to. storyOver: in an ending with nothing but a preview
   * after it, so the episode has been watched.
   */
  onProgress: (video: HTMLVideoElement, storyOver: boolean) => void;
  /** Called when it stops, at the end too. */
  onPause: () => void;
  /**
   * Shown over the picture when the last episode ends: what to say, and a
   * way on drawn with the class given, beside a button to watch it again.
   */
  finale?: { title: string; note?: string; action: (className: string) => ReactNode };
  /** Whether the player fills the window, where it cannot go full screen itself. */
  filled: boolean;
  onFill: (on: boolean) => void;
  /** Called when the server turns the stream away: the login or the link has ended. */
  onDenied: () => void;
};

// Openings start within the first few minutes, after a cold open at most;
// past this the unmarked skip is not offered.
const OPENING_WINDOW = 5 * 60;
// Long enough to read what comes next and stop it, short enough not to wait.
const UP_NEXT_SECONDS = 5;
// More than a short preview after the ending may be more story: its button
// skips the ending instead of leaving the episode, so what follows plays.
const STORY_AFTER_ENDING = 20;

// hls.js assumes 500 kbps until it has measured; friends watch over the LAN
// or Tailscale, so start high and let it step down when the link is slow.
const START_ESTIMATE = 8_000_000;

// A transcoded segment's first byte comes once ffmpeg has made it, which
// after a seek on a slow PC takes longer than the 10 s hls.js waits before
// giving up; the server stops a run that makes nothing for 90 s.
const FRAG_LOAD = {
  default: {
    maxTimeToFirstByteMs: 60_000,
    maxLoadTimeMs: 180_000,
    timeoutRetry: { maxNumRetry: 2, retryDelayMs: 0, maxRetryDelayMs: 0 },
    errorRetry: { maxNumRetry: 6, retryDelayMs: 1000, maxRetryDelayMs: 8000 },
  },
};

const button =
  'grid size-10 shrink-0 pointer-coarse:size-tap cursor-pointer place-items-center rounded-md hover:bg-on-scrim/10';
/** A button over the picture, above the controls: skip the opening, or the next episode at the ending. */
const overlayButton =
  'absolute right-4 bottom-24 pointer-coarse:bottom-28 h-auto rounded-md border-on-scrim/30 bg-scrim/60 px-4 py-2 text-sm font-semibold text-player-fg backdrop-blur hover:bg-scrim/80 hover:text-player-fg';

/** The video with its subtitles and controls, kept from one episode to the next. */
export function PlayerStage({
  workId,
  base,
  fontBase,
  playback,
  startAt,
  onNext,
  nextLabel,
  onPrevious,
  onProgress,
  onPause,
  finale,
  filled,
  onFill,
  onDenied,
}: PlayerStageProps) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const [subtitle, setSubtitle] = useState(() => preferredSubtitle(playback.subtitles) ?? SUBTITLES_OFF);
  const [audio, setAudio] = useState(() => preferredAudio(playback.audio, playback.defaultAudio));
  const [subtitleDelay, setSubtitleDelay] = useState(() => savedSubtitleDelay(workId));
  // Switching audio reloads the stream: resume where it was.
  const seekTo = useRef(startAt);
  // Asking for the stream again after it failed: a new address reloads it.
  const [attempt, setAttempt] = useState(0);
  const [over, setOver] = useState(false);
  // Seconds left before the next episode starts by itself, once this one ends.
  const [countdown, setCountdown] = useState<number>();
  const opening = playback.opening;
  const ending = playback.ending;
  const [inOpening, setInOpening] = useState(false);
  const [early, setEarly] = useState(startAt < OPENING_WINDOW);
  const [inEnding, setInEnding] = useState(false);
  const storyAfterEnding = ending !== undefined && playback.duration - ending.end > STORY_AFTER_ENDING;
  const storyOver = (time: number) => ending !== undefined && !storyAfterEnding && time >= ending.start;
  // Without a marked opening, a skip by a guess is offered while one may still come.
  const guessSkip = !opening && early;
  const [autoSkip, setAutoSkip] = useState(autoSkipOpening);
  // Skipped once per episode, so a viewer who goes back to it can watch it;
  // nor when the episode starts in it or past it, resumed or sent there by a
  // link: going back to it then is on purpose too.
  const autoSkipped = useRef(startedPast(opening, startAt));
  // Where the last time update had got to: the opening is skipped only when
  // playing runs into it, not when it is found to be there under way.
  const lastTime = useRef(startAt);
  // The episode whose video has loaded: until the next one's has, what the
  // element reports is still the last one's.
  const loaded = useRef<string>(undefined);
  // Whether the video reloading for another audio track was paused.
  const keepPaused = useRef(false);

  // The one video element plays episode after episode, so the iPhone's own
  // player and picture-in-picture carry on into the next; what belongs to
  // one episode starts afresh with the next.
  const [shown, setShown] = useState(base);
  if (shown !== base) {
    setShown(base);
    setSubtitle(preferredSubtitle(playback.subtitles) ?? SUBTITLES_OFF);
    setAudio(preferredAudio(playback.audio, playback.defaultAudio));
    setOver(false);
    setCountdown(undefined);
    setInOpening(false);
    setEarly(startAt < OPENING_WINDOW);
    setInEnding(false);
    seekTo.current = startAt;
    autoSkipped.current = startedPast(opening, startAt);
    lastTime.current = startAt;
  }

  useLandscapeFullscreen();
  useAutoPictureInPicture(videoRef, playback.mode);
  useMediaPosition(videoRef, playback.mode);

  // An opening found while the episode plays (its analysis just finished)
  // counts as one it started past when it is already behind: going back to
  // it is then on purpose too.
  const openingStart = opening?.start;
  useEffect(() => {
    if (openingStart !== undefined && lastTime.current > 0 && lastTime.current + RESUME_BACK >= openingStart)
      autoSkipped.current = true;
  }, [openingStart]);

  usePlayerKeys(videoRef, opening, onNext, onPrevious);

  // The page hands a new onNext at each render; the countdown must not restart with it.
  const goNext = useRef(onNext);
  useEffect(() => {
    goNext.current = onNext;
  });
  useEffect(() => {
    if (countdown === undefined) return;
    if (countdown === 0) {
      // Gone on, the card goes: it would offer the episode after the next.
      setCountdown(undefined);
      goNext.current?.();
      return;
    }
    const timer = window.setTimeout(() => setCountdown(countdown - 1), 1000);
    return () => window.clearTimeout(timer);
  }, [countdown]);

  const source = useMemo(
    () => ({
      src: `${base}/hls/master.m3u8?audio=${audio}${attempt ? `&retry=${attempt}` : ''}`,
      // Load from where it resumes, not from the start and then seek: a
      // transcoded episode would make the server start ffmpeg twice.
      engine: {
        hlsJs: {
          abrEwmaDefaultEstimate: START_ESTIMATE,
          fragLoadPolicy: FRAG_LOAD,
          startPosition: seekTo.current || -1,
        },
      },
    }),
    [base, audio, attempt],
  );
  const media = {
    ref: videoRef,
    autoPlay: true,
    playsInline: true,
    className: 'size-full',
    onLoadedMetadata: (e: SyntheticEvent<HTMLVideoElement>) => {
      loaded.current = base;
      applyPreferences(e.currentTarget);
      if (seekTo.current > 0) e.currentTarget.currentTime = seekTo.current;
      seekTo.current = 0;
      // Another audio track reloads the video: paused, it stays paused.
      if (keepPaused.current) e.currentTarget.pause();
      keepPaused.current = false;
      onProgress(e.currentTarget, storyOver(e.currentTarget.currentTime));
    },
    onTimeUpdate: (e: SyntheticEvent<HTMLVideoElement>) => {
      if (loaded.current !== base) return;
      // An opening found by ear that may be part of the story only offers its button.
      const ranInto = opening !== undefined && lastTime.current <= opening.start + 1;
      lastTime.current = e.currentTarget.currentTime;
      if (
        autoSkip &&
        opening?.auto &&
        ranInto &&
        !autoSkipped.current &&
        within(opening, e.currentTarget.currentTime)
      ) {
        autoSkipped.current = true;
        e.currentTarget.currentTime = opening.end;
      }
      setInOpening(within(opening, e.currentTarget.currentTime));
      setEarly(e.currentTarget.currentTime < OPENING_WINDOW);
      setInEnding(within(ending, e.currentTarget.currentTime));
      onProgress(e.currentTarget, storyOver(e.currentTarget.currentTime));
    },
    onPause: () => {
      if (loaded.current === base) onPause();
    },
    // A viewer who seeks into the opening, or past its start, means to be
    // there. The stream nudges the video a moment on when it starts or
    // stalls: no one chose that. Going back from the end to watch a scene
    // again stops the next episode coming.
    onSeeking: (e: SyntheticEvent<HTMLVideoElement>) => {
      const time = e.currentTarget.currentTime;
      if (loaded.current !== base || Math.abs(time - lastTime.current) < 2) return;
      lastTime.current = time;
      if (opening && time >= opening.start) autoSkipped.current = true;
      if (time < e.currentTarget.duration - 1) {
        setCountdown(undefined);
        setOver(false);
      }
    },
    onVolumeChange: (e: SyntheticEvent<HTMLVideoElement>) => savePreferences(e.currentTarget),
    // Loading a video resets its speed, which is not the viewer's choice.
    onRateChange: (e: SyntheticEvent<HTMLVideoElement>) => {
      if (e.currentTarget.readyState > 0) savePreferences(e.currentTarget);
    },
    onEnded: (e: SyntheticEvent<HTMLVideoElement>) => {
      if (loaded.current !== base) return;
      // Where the browser draws the video, or the screen is off, a countdown
      // on the page goes unseen, and a phone may stop its timers.
      if (onNext && (presentedByBrowser(e.currentTarget) || document.visibilityState === 'hidden')) onNext();
      else if (onNext) setCountdown(UP_NEXT_SECONDS);
      else setOver(true);
    },
    onPlay: () => {
      setOver(false);
      setCountdown(undefined);
    },
  };
  // Where to start again: where it got to, once it got anywhere; else
  // where it was to start.
  const keepPlace = () => {
    if (loaded.current === base) seekTo.current = videoRef.current?.currentTime ?? 0;
  };
  const retry = () => {
    keepPlace();
    loaded.current = undefined;
    setAttempt((n) => n + 1);
  };
  const storyboard = playback.storyboard && (
    <track kind="metadata" label="thumbnails" src={`${base}/storyboard/storyboard.vtt`} default />
  );

  return (
    <I18nProvider locale="zh-TW">
      <VideoPlayer>
        {/* The subtitles step up while the controls show, so the bar does not cover the line.
            The player takes focus for its keys when tapped; the controls showing say so, and
            the browser's own ring (blue on iOS) would only draw a line along its bottom edge. */}
        <Container
          data-player
          className={cn(
            'group/player relative aspect-video overflow-hidden bg-scrim outline-none not-data-controls-visible:cursor-none [&_.JASSUB]:transition-transform [&_.JASSUB]:duration-200 data-controls-visible:[&_.JASSUB]:-translate-y-14 pointer-coarse:data-controls-visible:[&_.JASSUB]:-translate-y-[7.5rem]',
            filled && 'aspect-auto flex-1',
          )}
        >
          {playback.mode === 'hls' ? (
            <HlsJsVideo {...media} source={source}>
              {storyboard}
            </HlsJsVideo>
          ) : (
            <Video {...media} src={`${base}/video${attempt ? `?retry=${attempt}` : ''}`}>
              {storyboard}
            </Video>
          )}
          <SubtitleLayer
            video={videoRef}
            base={base}
            fontBase={fontBase}
            track={subtitle === SUBTITLES_OFF ? null : subtitle}
            fonts={playback.fonts}
            delay={subtitleDelay}
          />
          <NativeSubtitles
            video={videoRef}
            base={base}
            track={subtitle === SUBTITLES_OFF ? null : subtitle}
            delay={subtitleDelay}
          />
          <BufferingIndicator className="pointer-events-none absolute inset-0 hidden place-items-center data-[visible]:grid">
            <span className="size-10 animate-spin rounded-full border-4 border-on-scrim/25 border-t-player-fg" />
          </BufferingIndicator>
          {inOpening && (
            <Button variant="outline" onClick={() => skipPast(videoRef.current, opening)} className={overlayButton}>
              {m.player_skip_intro()}
              <ChevronRight aria-hidden />
            </Button>
          )}
          {inEnding && storyAfterEnding && (
            <Button variant="outline" onClick={() => skipPast(videoRef.current, ending)} className={overlayButton}>
              {m.player_skip_ending()}
              <ChevronRight aria-hidden />
            </Button>
          )}
          {inEnding && !storyAfterEnding && onNext && (
            <Button variant="outline" onClick={onNext} className={overlayButton}>
              {m.player_next()}
              <ChevronRight aria-hidden />
            </Button>
          )}
          {countdown !== undefined && onNext && (
            <EndCard
              eyebrow={m.player_up_next()}
              title={nextLabel}
              note={<span aria-live="polite">{m.player_up_next_in({ seconds: countdown })}</span>}
            >
              <Button onClick={onNext} className={endCardPrimary}>
                {m.player_play_now()}
              </Button>
              <Button variant="outline" onClick={() => setCountdown(undefined)} className={endCardSecondary}>
                {m.common_cancel()}
              </Button>
            </EndCard>
          )}
          {over && finale && (
            <EndCard title={finale.title} note={finale.note}>
              {finale.action(endCardPrimary)}
              <Button
                variant="outline"
                onClick={() => {
                  if (!videoRef.current) return;
                  videoRef.current.currentTime = 0;
                  void videoRef.current.play();
                }}
                className={endCardSecondary}
              >
                <RotateCcw size={16} />
                {m.player_replay()}
              </Button>
            </EndCard>
          )}
          <PlaybackError onRetry={retry} onDenied={onDenied} />

          <Controls.Root>
            <Controls.Content className="absolute inset-x-0 bottom-0 flex flex-col gap-2 bg-gradient-to-t from-scrim/75 to-transparent px-4 pt-7 pb-3 text-player-fg transition-opacity not-data-visible:pointer-events-none not-data-visible:opacity-0">
              <SeekBar
                duration={playback.duration}
                opening={opening}
                ending={ending}
                storyboard={Boolean(playback.storyboard)}
              />
              <Controls.Group className="flex items-center gap-1.5 max-sm:gap-1">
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
                {/* The narrowest phones have room for where it is, not how long; nor
                    other phones while the guessed skip takes the room. */}
                <span className="ml-1 whitespace-nowrap tabular-nums">
                  <Time.Value type="current" />
                  <span className={cn('max-[380px]:hidden', guessSkip && 'max-sm:hidden')}>
                    {' / '}
                    <Time.Value type="duration" />
                  </span>
                </span>
                <span className="flex-1" />
                {/* With the opening marked, the button over the picture skips it.
                    Without, a guess is offered only while an opening may still come. */}
                {guessSkip && (
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => skipPast(videoRef.current, opening)}
                    className="shrink-0 border-on-scrim/25 bg-transparent text-sm text-player-fg hover:bg-on-scrim/10 hover:text-player-fg max-sm:px-2.5 max-sm:text-[13px]"
                    title={m.player_skip_opening({ seconds: SKIP_OPENING })}
                  >
                    {m.player_skip_intro()}
                  </Button>
                )}
                <SettingsMenu
                  // Made afresh, so closed, when the up-next or finale card comes up: it would cover its buttons.
                  key={countdown !== undefined || over ? 'ending' : 'playing'}
                  subtitles={playback.subtitles.map((s) => ({ value: s.id, label: subtitleLabel(s) }))}
                  subtitle={subtitle}
                  onSubtitle={(id) => {
                    setSubtitle(id);
                    saveSubtitle(playback.subtitles.find((t) => t.id === id) ?? null);
                  }}
                  subtitleDelay={subtitleDelay}
                  onSubtitleDelay={(seconds) => {
                    setSubtitleDelay(seconds);
                    saveSubtitleDelay(workId, seconds);
                  }}
                  audio={playback.audio.map((a) => ({ value: String(a.index), label: audioLabel(a) }))}
                  audioValue={String(audio)}
                  onAudio={(value) => {
                    keepPlace();
                    keepPaused.current = loaded.current === base && videoRef.current?.paused === true;
                    setAudio(Number(value));
                    saveAudio(playback.audio.find((a) => a.index === Number(value)));
                  }}
                  autoSkip={opening?.auto ? autoSkip : undefined}
                  onAutoSkip={(on) => {
                    setAutoSkip(on);
                    saveAutoSkip(on);
                  }}
                />
                {/* Only where the browser offers it: not in an iPhone home-screen app. */}
                <PiPButton className={button} aria-label={m.player_pip()}>
                  <PictureInPicture2 size={18} aria-hidden />
                </PiPButton>
                {systemPlayerAvailable() && (
                  <button
                    type="button"
                    onClick={() => enterSystemPlayer(videoRef.current)}
                    aria-label={m.player_system_fullscreen()}
                    className={button}
                  >
                    <TvMinimalPlay size={18} aria-hidden />
                  </button>
                )}
                {playerFullscreenAvailable() ? (
                  <FullscreenButton
                    className={button}
                    render={(props, state) => (
                      <button
                        {...props}
                        aria-label={state.fullscreen ? m.player_exit_fullscreen() : m.player_fullscreen()}
                      >
                        {state.fullscreen ? <Minimize size={18} aria-hidden /> : <Maximize size={18} aria-hidden />}
                      </button>
                    )}
                  />
                ) : (
                  <button
                    type="button"
                    onClick={() => onFill(!filled)}
                    aria-label={filled ? m.player_exit_fullscreen() : m.player_fullscreen()}
                    className={button}
                  >
                    {filled ? <Minimize size={18} aria-hidden /> : <Maximize size={18} aria-hidden />}
                  </button>
                )}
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

/**
 * Whether an episode starts in or past its opening, which is then not
 * skipped by itself: resumed or linked there. A resume starts a few seconds
 * before where the viewer left, who may have left just into the opening.
 */
function startedPast(opening: Playback['opening'], startAt: number) {
  return startAt > 0 && opening != null && startAt + RESUME_BACK >= opening.start;
}

/** How far before where the viewer left an episode resumes: as PlayerPage resumes it. */
const RESUME_BACK = 3;

/**
 * What went wrong when the video stops for good, with a way to ask again.
 * Read from the player, which hears the stream's errors; the video element
 * itself does not, while hls.js feeds it.
 */
function PlaybackError({ onRetry, onDenied }: { onRetry: () => void; onDenied: () => void }) {
  const error = usePlayer((s) => s.error);
  // hls.js hands over the HTTP answer that failed; the browser's own player does not.
  const status = (error as { data?: { response?: { code?: number } } } | null)?.data?.response?.code;
  const denied = status === 401 || status === 403;
  useEffect(() => {
    if (denied) onDenied();
  }, [denied, onDenied]);
  if (!error) return null;
  const gone = status === 404 || (status === undefined && error.code === MediaError.MEDIA_ERR_SRC_NOT_SUPPORTED);
  let text = m.player_error_network();
  if (gone) text = m.player_unreadable();
  // The server cannot encode now: its disk nearly full, or no ffmpeg.
  else if (status === 503) text = m.player_error_unavailable();
  else if (error.code === MediaError.MEDIA_ERR_DECODE) text = m.player_error_decode();
  // Over the controls too: they cannot play what failed, and the retry
  // would sit on the seek bar.
  return (
    // data-interactive: a tap on it is not a tap on the video, to play or pause.
    <div
      data-interactive
      className="absolute inset-0 z-10 grid place-items-center bg-player-bg/90 p-8 text-center text-player-fg"
    >
      <div className="flex flex-col items-center gap-4">
        <p>{text}</p>
        {!gone && (
          <Button variant="outline" onClick={onRetry} className={endCardSecondary}>
            <RotateCcw size={16} />
            {m.common_retry()}
          </Button>
        )}
      </div>
    </div>
  );
}
