import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage, type AlbumDetail } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Label } from '@/components/ui/label';
import { TextField } from '@/components/ui/text-field';
import { m } from '@/paraglide/messages';

/** The admin changes an album's title, artist and R18 mark; its folder stays as it is. */
export function AlbumDialog({ album, onClose }: { album: AlbumDetail; onClose: () => void }) {
  const [title, setTitle] = useState(album.title);
  const [artist, setArtist] = useState(album.artist);
  const [r18, setR18] = useState(album.r18);
  const queryClient = useQueryClient();
  const save = $api.useMutation('put', '/music/albums/{id}', {
    onSuccess: async () => {
      await invalidatePaths(queryClient, '/music');
      onClose();
    },
  });
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-[480px]">
        <DialogHeader>
          <DialogTitle>{m.music_edit_album()}</DialogTitle>
        </DialogHeader>
        <form
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate({
              params: { path: { id: album.id } },
              body: { title: title.trim(), artist: artist.trim(), r18 },
            });
          }}
        >
          <TextField label={m.music_album_title()} required maxLength={100} value={title} onValueChange={setTitle} />
          <TextField label={m.music_artist()} maxLength={100} value={artist} onValueChange={setArtist} />
          <Label className="flex items-center gap-2 font-normal">
            <Checkbox checked={r18} onCheckedChange={setR18} />
            {m.music_r18()}
          </Label>
          {save.error && (
            <p role="alert" className="text-destructive">
              {errorMessage(save.error)}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={onClose}>
              {m.common_cancel()}
            </Button>
            <Button type="submit" disabled={!title.trim() || save.isPending}>
              {save.isPending ? m.common_saving() : m.common_save()}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
