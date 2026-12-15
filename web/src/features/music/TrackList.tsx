import { Download, Ellipsis, ListPlus, Volume2 } from 'lucide-react';
import { Fragment, useState, type ReactNode } from 'react';
import type { MusicTrack } from '@/api/client';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';
import { AddToPlaylistDialog } from './AddToPlaylistDialog';
import { playQueue, useNowPlaying } from './player';

type TrackListProps = {
  tracks: MusicTrack[];
  /** A playlist's tracks come from several albums: each says its own. */
  showAlbum?: boolean;
  /** Whether the listener may save the files. */
  download: boolean;
  /** More a row's menu offers (a playlist's: move and take out). */
  more?: (index: number) => ReactNode;
};

/** Tracks in order; one tapped plays, and the ones after it follow. */
export function TrackList({ tracks, showAlbum, download, more }: TrackListProps) {
  const playing = useNowPlaying();
  const [adding, setAdding] = useState<number[]>();
  const discs = new Set(tracks.map((t) => t.disc)).size > 1 && !showAlbum;
  return (
    <ol className="flex flex-col">
      {tracks.map((t, i) => {
        const now = playing?.id === t.id;
        return (
          <Fragment key={`${i}-${t.id}`}>
            {discs && t.disc !== tracks[i - 1]?.disc && (
              <li className="px-3 pt-4 pb-1 text-[13px] font-semibold text-subtle-foreground">
                {t.disc > 0 ? m.music_disc({ disc: t.disc }) : m.music_disc_none()}
              </li>
            )}
            <li className="group flex items-center gap-1 rounded-lg hover:bg-accent">
              <button
                type="button"
                onClick={() => playQueue(tracks, i)}
                aria-current={now ? 'true' : undefined}
                className="flex min-h-11 min-w-0 flex-1 cursor-pointer items-center gap-3 px-3 py-2 text-left"
              >
                <span className="w-7 shrink-0 text-right text-[13px] text-subtle-foreground tabular-nums">
                  {now ? <Volume2 size={16} className="ml-auto text-primary" aria-hidden /> : t.number || i + 1}
                </span>
                <span className="flex min-w-0 flex-col">
                  <span className={cn('truncate', now && 'font-semibold')}>{t.title}</span>
                  {showAlbum && <span className="truncate text-[12px] text-subtle-foreground">{t.albumTitle}</span>}
                </span>
              </button>
              <DropdownMenu>
                <DropdownMenuTrigger
                  aria-label={m.common_action_for({ action: m.music_track_menu(), name: t.title })}
                  className="mr-1 grid size-8 shrink-0 cursor-pointer place-items-center rounded-full text-subtle-foreground hover:bg-muted pointer-coarse:size-tap"
                >
                  <Ellipsis size={18} />
                </DropdownMenuTrigger>
                <DropdownMenuContent>
                  <DropdownMenuItem onClick={() => setAdding([t.id])}>
                    <ListPlus />
                    {m.music_add_to_playlist()}
                  </DropdownMenuItem>
                  {download && (
                    <DropdownMenuItem render={<a href={`/api/music/tracks/${t.id}/download`} download />}>
                      <Download />
                      {m.music_download()}
                    </DropdownMenuItem>
                  )}
                  {more?.(i)}
                </DropdownMenuContent>
              </DropdownMenu>
            </li>
          </Fragment>
        );
      })}
      {adding && <AddToPlaylistDialog tracks={adding} onClose={() => setAdding(undefined)} />}
    </ol>
  );
}
