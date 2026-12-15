import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { ArrowDown, ArrowUp, Pencil, Play, Trash2, X } from 'lucide-react';
import { useState } from 'react';
import { $api, api, errorMessage, type MusicTrack } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { BackLink } from '@/components/ui/back-link';
import { Button } from '@/components/ui/button';
import { DropdownMenuItem } from '@/components/ui/dropdown-menu';
import { pageFrame } from '@/components/ui/page';
import { useTitle } from '@/components/ui/use-title';
import { ConfirmDialog } from '@/features/files/dialogs';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';
import { PlaylistNameDialog } from './PlaylistNameDialog';
import { TrackList } from './TrackList';
import { playQueue } from './player';

/** One of the listener's playlists: play it, put its tracks in order, rename or delete it. */
export function PlaylistPage({ playlistId, download }: { playlistId: number; download: boolean }) {
  const path = { params: { path: { id: playlistId } } };
  const { data: playlist } = $api.useSuspenseQuery('get', '/music/playlists/{id}', path);
  const [open, setOpen] = useState<'rename' | 'delete'>();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  useTitle(playlist.name);

  const set = useMutation({
    mutationFn: async ({ name, tracks }: { name: string; tracks: MusicTrack[] }) => {
      const { error } = await api.PUT('/music/playlists/{id}', {
        ...path,
        body: { name, tracks: tracks.map((t) => t.id) },
      });
      if (error) throw error;
    },
    onSettled: () => invalidatePaths(queryClient, '/music/playlists'),
  });
  const reorder = (tracks: MusicTrack[]) => set.mutate({ name: playlist.name, tracks });
  const move = (i: number, by: number) => {
    const tracks = [...playlist.tracks];
    const [t] = tracks.splice(i, 1);
    if (t) tracks.splice(i + by, 0, t);
    reorder(tracks);
  };

  return (
    <main id="main" className={cn(pageFrame, 'flex flex-col gap-6 pt-5 pb-10 md:pt-8')}>
      <BackLink to="/music">{m.nav_music()}</BackLink>
      <header className="flex flex-col gap-2">
        <h1 className="text-[26px] leading-tight font-bold md:text-[32px]">{playlist.name}</h1>
        <p className="text-subtle-foreground">{m.music_track_count({ count: playlist.tracks.length })}</p>
        <div className="mt-2 flex flex-wrap gap-2">
          <Button disabled={playlist.tracks.length === 0} onClick={() => playQueue(playlist.tracks)}>
            <Play />
            {m.music_play_all()}
          </Button>
          <Button variant="outline" onClick={() => setOpen('rename')}>
            <Pencil />
            {m.music_rename_playlist()}
          </Button>
          <Button variant="outline" onClick={() => setOpen('delete')}>
            <Trash2 />
            {m.music_delete_playlist()}
          </Button>
        </div>
      </header>
      {set.error && (
        <p role="alert" className="text-destructive">
          {errorMessage(set.error)}
        </p>
      )}
      {playlist.tracks.length === 0 ? (
        <p className="text-muted-foreground">{m.music_playlist_empty()}</p>
      ) : (
        <TrackList
          tracks={playlist.tracks}
          showAlbum
          download={download}
          more={(i) => (
            <>
              {i > 0 && (
                <DropdownMenuItem onClick={() => move(i, -1)}>
                  <ArrowUp />
                  {m.music_move_up()}
                </DropdownMenuItem>
              )}
              {i < playlist.tracks.length - 1 && (
                <DropdownMenuItem onClick={() => move(i, 1)}>
                  <ArrowDown />
                  {m.music_move_down()}
                </DropdownMenuItem>
              )}
              <DropdownMenuItem onClick={() => reorder(playlist.tracks.filter((_, j) => j !== i))}>
                <X />
                {m.music_remove_from_playlist()}
              </DropdownMenuItem>
            </>
          )}
        />
      )}
      {open === 'rename' && (
        <PlaylistNameDialog
          title={m.music_rename_playlist()}
          initial={playlist.name}
          onClose={() => setOpen(undefined)}
          run={(name) =>
            api.PUT('/music/playlists/{id}', { ...path, body: { name, tracks: playlist.tracks.map((t) => t.id) } })
          }
          onDone={() => invalidatePaths(queryClient, '/music/playlists')}
        />
      )}
      {open === 'delete' && (
        <ConfirmDialog
          title={m.music_delete_playlist_title({ name: playlist.name })}
          explain={m.music_delete_playlist_explain()}
          action={m.music_delete_playlist()}
          onClose={() => setOpen(undefined)}
          run={() => api.DELETE('/music/playlists/{id}', path)}
          onDone={async () => {
            await navigate({ to: '/music' });
            await invalidatePaths(queryClient, '/music/playlists');
          }}
        />
      )}
    </main>
  );
}
