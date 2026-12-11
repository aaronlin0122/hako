import { useQueryClient } from '@tanstack/react-query';
import { useCallback, useRef, useState } from 'react';
import { $api, errorMessage, type Episode } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { IconMore } from '@/components/ui/icons';
import { useDismiss } from '@/components/ui/use-dismiss';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';

/** A small menu on an episode card to mark it watched or not without playing it. */
export function EpisodeMenu({ episode, first, className }: { episode: Episode; first: boolean; className?: string }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const close = useCallback(() => setOpen(false), []);
  useDismiss(ref, open, close);
  const queryClient = useQueryClient();
  const mark = $api.useMutation('put', '/anime/episodes/{id}/watched', {
    onSuccess: async () => {
      setOpen(false);
      await invalidatePaths(queryClient, '/anime');
    },
  });
  const send = (watched: boolean, earlier = false) =>
    mark.mutate({ params: { path: { id: episode.id } }, body: { watched, earlier } });

  const item = 'rounded-lg px-3 py-2 text-left hover:bg-accent disabled:opacity-50';
  return (
    <div ref={ref} className={cn('relative', className)}>
      <button
        type="button"
        aria-label={m.anime_episode_menu()}
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
        className="grid size-8 cursor-pointer place-items-center rounded-full bg-scrim/60 text-on-scrim backdrop-blur hover:bg-scrim/80"
      >
        <IconMore size={18} />
      </button>
      {open && (
        <div className="absolute top-10 left-0 z-20 flex w-52 flex-col rounded-xl border border-border bg-card p-1.5 text-sm text-foreground shadow-lift">
          {episode.finished || episode.position > 0 ? (
            <button type="button" disabled={mark.isPending} onClick={() => send(false)} className={item}>
              {m.anime_mark_unwatched()}
            </button>
          ) : (
            <button type="button" disabled={mark.isPending} onClick={() => send(true)} className={item}>
              {m.anime_mark_watched()}
            </button>
          )}
          {!first && (
            <button type="button" disabled={mark.isPending} onClick={() => send(true, true)} className={item}>
              {m.anime_mark_watched_through()}
            </button>
          )}
          {mark.error && <p className="px-3 py-1.5 text-[13px] text-primary">{errorMessage(mark.error)}</p>}
        </div>
      )}
    </div>
  );
}
