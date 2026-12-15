import { useState, type FormEvent } from 'react';
import { useMutation } from '@tanstack/react-query';
import { errorMessage } from '@/api/client';
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { TextField } from '@/components/ui/text-field';
import { m } from '@/paraglide/messages';

/** What an API call answers: its data, or the error it failed with. */
type Answer = { error?: unknown };

/** Runs a call, failing with its error, for useMutation. */
async function must(answer: Promise<Answer>) {
  const { error } = await answer;
  if (error) throw error;
}

type NameDialogProps = {
  title: string;
  initial: string;
  onClose: () => void;
  /** Sends the name typed. */
  run: (name: string) => Promise<Answer>;
  onDone: () => unknown;
};

/** Asks for a name, for a new folder or a new name. */
export function NameDialog({ title, initial, onClose, run, onDone }: NameDialogProps) {
  const [name, setName] = useState(initial);
  const save = useMutation({
    mutationFn: (n: string) => must(run(n)),
    onSuccess: async () => {
      onClose();
      await onDone();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (name.trim()) save.mutate(name.trim());
  };
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-[440px]">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        <form onSubmit={submit} className="flex flex-col gap-4">
          <TextField
            label={m.files_name()}
            value={name}
            onValueChange={setName}
            autoFocus
            maxLength={255}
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

type ConfirmDialogProps = {
  title: string;
  explain: string;
  /** The button that does it. */
  action: string;
  onClose: () => void;
  run: () => Promise<Answer>;
  onDone: () => unknown;
};

/** Asks before something that takes things away. */
export function ConfirmDialog({ title, explain, action, onClose, run, onDone }: ConfirmDialogProps) {
  const go = useMutation({
    mutationFn: () => must(run()),
    onSuccess: async () => {
      onClose();
      await onDone();
    },
  });
  return (
    <AlertDialog open onOpenChange={(o) => !o && onClose()}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{explain}</AlertDialogDescription>
        </AlertDialogHeader>
        {go.error && (
          <p role="alert" className="text-[13px] text-destructive">
            {errorMessage(go.error)}
          </p>
        )}
        <AlertDialogFooter>
          <AlertDialogCancel>{m.common_cancel()}</AlertDialogCancel>
          <Button variant="destructive" disabled={go.isPending} onClick={() => go.mutate()}>
            {action}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
