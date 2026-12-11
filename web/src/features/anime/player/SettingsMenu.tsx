import { Menu, usePlaybackRateOptions, useQualityOptions } from '@videojs/react';
import type { ReactNode } from 'react';
import { m } from '@/paraglide/messages';

export const SUBTITLES_OFF = 'off';

type Choice = { value: string; label: string };

type SettingsMenuProps = {
  subtitles: Choice[];
  subtitle: string;
  onSubtitle: (value: string) => void;
  /** Seconds the subtitles show later; negative is earlier. */
  subtitleDelay: number;
  onSubtitleDelay: (seconds: number) => void;
  audio: Choice[];
  audioValue: string;
  onAudio: (value: string) => void;
  /** Whether openings are skipped; absent when the episode marks none. */
  autoSkip?: boolean;
  onAutoSkip: (on: boolean) => void;
};

/**
 * Quality, speed, subtitles, their timing, audio track and skipping the
 * opening, each a submenu of one gear button.
 */
const delays = [-2, -1, -0.5, 0, 0.5, 1, 2];

function delayLabel(seconds: number): string {
  if (seconds === 0) return m.player_subtitle_delay_none();
  return seconds < 0
    ? m.player_subtitle_delay_earlier({ seconds: -seconds })
    : m.player_subtitle_delay_later({ seconds });
}

export function SettingsMenu({
  subtitles,
  subtitle,
  onSubtitle,
  subtitleDelay,
  onSubtitleDelay,
  audio,
  audioValue,
  onAudio,
  autoSkip,
  onAutoSkip,
}: SettingsMenuProps) {
  const quality = useQualityOptions();
  const hasQuality = quality?.state.availability === 'available';
  const speed = usePlaybackRateOptions({ formatRate: (rate) => (rate === 1 ? m.player_speed_normal() : `${rate}×`) });
  const subtitleChoices = [{ value: SUBTITLES_OFF, label: m.player_subtitles_off() }, ...subtitles];

  return (
    <Menu.Root side="top" align="end">
      <Menu.Trigger
        aria-label={m.player_settings()}
        render={
          <button
            type="button"
            className="grid size-10 cursor-pointer place-items-center rounded-md hover:bg-on-scrim/10"
          />
        }
      >
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden>
          <circle cx="12" cy="12" r="3" />
          <path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z" />
        </svg>
      </Menu.Trigger>
      <Menu.Popup className="min-w-60 overflow-hidden rounded-lg bg-player-panel/95 p-1.5 text-sm text-player-fg shadow-lg backdrop-blur">
        {/* While a submenu is open it takes the whole popup. */}
        <Menu.Content className="flex flex-col data-[child-open]:[&>[data-item]]:hidden">
          {hasQuality && (
            <Submenu
              title={m.player_quality()}
              value={quality.value}
              valueLabel={quality.selectedLabel}
              choices={quality.options.map((o) => ({ value: o.value, label: o.label }))}
              onChange={quality.setValue}
            />
          )}
          {speed && !speed.hidden && (
            <Submenu
              title={m.player_speed()}
              value={speed.value}
              valueLabel={speed.selectedLabel}
              choices={speed.options.map((o) => ({ value: o.value, label: o.label }))}
              onChange={speed.setValue}
            />
          )}
          {subtitles.length > 0 && (
            <Submenu
              title={m.player_subtitles()}
              value={subtitle}
              valueLabel={subtitleChoices.find((c) => c.value === subtitle)?.label ?? ''}
              choices={subtitleChoices}
              onChange={onSubtitle}
            />
          )}
          {subtitle !== SUBTITLES_OFF && (
            <Submenu
              title={m.player_subtitle_delay()}
              value={String(subtitleDelay)}
              valueLabel={delayLabel(subtitleDelay)}
              choices={delays.map((d) => ({ value: String(d), label: delayLabel(d) }))}
              onChange={(v) => onSubtitleDelay(Number(v))}
            />
          )}
          {audio.length > 1 && (
            <Submenu
              title={m.player_audio()}
              value={audioValue}
              valueLabel={audio.find((c) => c.value === audioValue)?.label ?? ''}
              choices={audio}
              onChange={onAudio}
            />
          )}
          {autoSkip !== undefined && (
            <Submenu
              title={m.player_auto_skip()}
              value={autoSkip ? 'on' : 'off'}
              valueLabel={autoSkip ? m.player_auto_skip_on() : m.player_auto_skip_off()}
              choices={[
                { value: 'on', label: m.player_auto_skip_on() },
                { value: 'off', label: m.player_auto_skip_off() },
              ]}
              onChange={(v) => onAutoSkip(v === 'on')}
            />
          )}
        </Menu.Content>
      </Menu.Popup>
    </Menu.Root>
  );
}

type SubmenuProps = {
  title: string;
  value: string;
  valueLabel: ReactNode;
  choices: Choice[];
  onChange: (value: string) => void;
};

const itemClass =
  'flex min-h-9 cursor-pointer items-center gap-3 rounded-md px-2.5 outline-none data-[highlighted]:bg-on-scrim/10';

function Submenu({ title, value, valueLabel, choices, onChange }: SubmenuProps) {
  return (
    <Menu.Root>
      <Menu.Trigger
        render={(props) => (
          <div {...props} className={itemClass}>
            <span className="flex-1">{title}</span>
            <span className="text-player-muted">{valueLabel}</span>
            <span aria-hidden className="text-player-muted">
              ›
            </span>
          </div>
        )}
      />
      <Menu.Content className="flex flex-col">
        <Menu.Item className={`${itemClass} mb-1 border-b border-player-line font-semibold`}>
          <span aria-hidden>‹</span>
          {title}
        </Menu.Item>
        <Menu.RadioGroup value={value} onValueChange={onChange} aria-label={title} className="flex flex-col">
          {choices.map((c) => (
            <Menu.RadioItem key={c.value} value={c.value} className={itemClass}>
              <span className="w-4 text-player-accent">
                <Menu.ItemIndicator checked={c.value === value} forceMount>
                  {c.value === value ? '✓' : ''}
                </Menu.ItemIndicator>
              </span>
              <span className="flex-1">{c.label}</span>
            </Menu.RadioItem>
          ))}
        </Menu.RadioGroup>
      </Menu.Content>
    </Menu.Root>
  );
}
