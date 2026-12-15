import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ListMusic } from 'lucide-react';
import { useState } from 'react';
import { $api, api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { TextField } from '@/components/ui/text-field';
import { m } from '@/paraglide/messages';

type AddToPlaylistDialogProps = { tracks: number[]; onClose: () => void };

/** Puts tracks at the end of one of the listener's playlists, or of a new one. */
export function AddToPlaylistDialog({ tracks, onClose }: AddToPlaylistDialogProps) {
  const playlists = $api.useQuery('get', '/music/playlists');
  const [name, setName] = useState('');
  const queryClient = useQueryClient();
  const add = useMutation({
    mutationFn: async (to: number | string) => {
      let id = to;
      if (typeof id === 'string') {
        const made = await api.POST('/music/playlists', { body: { name: id } });
        if (made.error) throw made.error;
        id = made.data.id;
      }
      const { error } = await api.POST('/music/playlists/{id}/tracks', {
        params: { path: { id } },
        body: { tracks },
      });
      if (error) throw error;
    },
    onSuccess: async () => {
      await invalidatePaths(queryClient, '/music/playlists');
      onClose();
    },
  });
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-[440px]">
        <DialogHeader>
          <DialogTitle>{m.music_add_to_playlist()}</DialogTitle>
        </DialogHeader>
        {playlists.data && playlists.data.length > 0 && (
          <ul className="-mx-2 flex max-h-[45dvh] flex-col overflow-y-auto">
            {playlists.data.map((p) => (
              <li key={p.id}>
                <button
                  type="button"
                  disabled={add.isPending}
                  onClick={() => add.mutate(p.id)}
                  className="flex min-h-11 w-full cursor-pointer items-center gap-3 rounded-lg px-2 text-left hover:bg-accent disabled:opacity-50"
                >
                  <ListMusic size={18} className="shrink-0 text-subtle-foreground" aria-hidden />
                  <span className="min-w-0 flex-1 truncate">{p.name}</span>
                  <span className="text-[12px] text-subtle-foreground tabular-nums">
                    {m.music_track_count({ count: p.trackCount })}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        )}
        <form
          className="flex items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (name.trim()) add.mutate(name.trim());
          }}
        >
          <TextField
            label={m.music_new_playlist()}
            value={name}
            onValueChange={setName}
            maxLength={50}
            className="flex-1"
          />
          <Button type="submit" variant="outline" disabled={!name.trim() || add.isPending}>
            {m.music_create_and_add()}
          </Button>
        </form>
        {add.error && (
          <p role="alert" className="text-[13px] text-destructive">
            {errorMessage(add.error)}
          </p>
        )}
      </DialogContent>
    </Dialog>
  );
}
