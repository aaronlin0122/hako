import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage, type Episode } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Download, Ellipsis } from 'lucide-react';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';

/** A small menu on an episode card to mark it watched or not without playing it. */
type EpisodeMenuProps = {
  episode: Episode;
  first: boolean;
  /** Whether the viewer may save the episode's file. */
  canDownload: boolean;
  className?: string;
};

export function EpisodeMenu({ episode, first, canDownload, className }: EpisodeMenuProps) {
  const [open, setOpen] = useState(false);
  const queryClient = useQueryClient();
  const mark = $api.useMutation('put', '/anime/episodes/{id}/watched', {
    onSuccess: async () => {
      setOpen(false);
      await invalidatePaths(queryClient, '/anime');
    },
  });
  const send = (watched: boolean, earlier = false) =>
    mark.mutate({ params: { path: { id: episode.id } }, body: { watched, earlier } });

  return (
    <DropdownMenu
      open={open}
      onOpenChange={(o) => {
        setOpen(o);
        // A failure from before is not this time's.
        if (o) mark.reset();
      }}
    >
      <DropdownMenuTrigger
        aria-label={m.anime_episode_menu()}
        className={cn(
          'grid size-8 cursor-pointer pointer-coarse:size-tap place-items-center rounded-full bg-scrim/60 text-on-scrim backdrop-blur hover:bg-scrim/80',
          className,
        )}
      >
        <Ellipsis size={18} />
      </DropdownMenuTrigger>
      <DropdownMenuContent>
        {/* One stopped part way can go either way: watched, or back to unwatched. */}
        {!episode.finished && (
          <DropdownMenuItem closeOnClick={false} disabled={mark.isPending} onClick={() => send(true)}>
            {m.anime_mark_watched()}
          </DropdownMenuItem>
        )}
        {(episode.finished || episode.position > 0) && (
          <DropdownMenuItem closeOnClick={false} disabled={mark.isPending} onClick={() => send(false)}>
            {m.anime_mark_unwatched()}
          </DropdownMenuItem>
        )}
        {!first && (
          <DropdownMenuItem closeOnClick={false} disabled={mark.isPending} onClick={() => send(true, true)}>
            {m.anime_mark_watched_through()}
          </DropdownMenuItem>
        )}
        {canDownload && (
          <DropdownMenuItem render={<a href={`/api/anime/episodes/${episode.id}/download`} download />}>
            <Download />
            {m.anime_download_episode()}
          </DropdownMenuItem>
        )}
        {mark.error && <p className="px-3 py-1.5 text-[13px] text-destructive">{errorMessage(mark.error)}</p>}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
