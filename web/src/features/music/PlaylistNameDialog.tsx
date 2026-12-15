import { useMutation } from '@tanstack/react-query';
import { useState } from 'react';
import { errorMessage } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { TextField } from '@/components/ui/text-field';
import { m } from '@/paraglide/messages';

type PlaylistNameDialogProps = {
  title: string;
  initial: string;
  onClose: () => void;
  /** Sends the name typed. */
  run: (name: string) => Promise<{ error?: unknown }>;
  onDone: () => unknown;
};

/** Asks for a playlist's name, new or changed. */
export function PlaylistNameDialog({ title, initial, onClose, run, onDone }: PlaylistNameDialogProps) {
  const [name, setName] = useState(initial);
  const save = useMutation({
    mutationFn: async (n: string) => {
      const { error } = await run(n);
      if (error) throw error;
    },
    onSuccess: async () => {
      onClose();
      await onDone();
    },
  });
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-[440px]">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        <form
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            if (name.trim()) save.mutate(name.trim());
          }}
        >
          <TextField
            label={m.music_playlist_name()}
            value={name}
            onValueChange={setName}
            autoFocus
            maxLength={50}
            error={save.error ? errorMessage(save.error) : undefined}
          />
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={onClose}>
              {m.common_cancel()}
            </Button>
            <Button type="submit" disabled={!name.trim() || save.isPending}>
              {save.isPending ? m.common_saving() : m.common_save()}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
