import { Keyboard } from 'lucide-react';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { m } from '@/paraglide/messages';

/** The player's keys, as PlayerStage and its Hotkeys bind them. */
const keys = (): { keys: string[]; action: string }[] => [
  { keys: [m.player_key_space(), 'K'], action: m.player_keys_play() },
  { keys: ['←', '→'], action: m.player_keys_seek() },
  { keys: ['↑', '↓'], action: m.player_volume() },
  { keys: ['M'], action: m.player_mute() },
  { keys: ['F'], action: m.player_fullscreen() },
  { keys: ['S'], action: m.player_skip_intro() },
  { keys: ['P', 'N'], action: m.player_keys_episodes() },
];

/** A keyboard button beside the player that a mouse hovers to see its keys; a phone has none. */
export function KeysTip() {
  return (
    <Popover>
      <PopoverTrigger
        openOnHover
        delay={100}
        aria-label={m.player_keys()}
        className="grid size-8 cursor-pointer place-items-center rounded-md text-subtle-foreground outline-none hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50 data-popup-open:text-foreground"
      >
        <Keyboard size={18} aria-hidden />
      </PopoverTrigger>
      <PopoverContent align="end" className="w-64 text-[13px]">
        <p className="font-semibold">{m.player_keys()}</p>
        <dl className="grid grid-cols-[auto_1fr] items-center gap-x-4 gap-y-1.5">
          {keys().map((row) => (
            <div key={row.action} className="contents">
              <dt className="flex gap-1">
                {row.keys.map((k) => (
                  <kbd
                    key={k}
                    className="min-w-6 rounded border border-border bg-muted px-1.5 py-px text-center text-[12px] font-medium"
                  >
                    {k}
                  </kbd>
                ))}
              </dt>
              <dd className="text-muted-foreground">{row.action}</dd>
            </div>
          ))}
        </dl>
        <p className="text-[12px] text-subtle-foreground">{m.player_keys_settings()}</p>
      </PopoverContent>
    </Popover>
  );
}
