import { useQueryClient } from '@tanstack/react-query';
import { useState, type ReactNode } from 'react';
import { $api, errorMessage, type TMDBImage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Toggle } from '@/components/ui/toggle';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { getLocale } from '@/paraglide/runtime';
import { m } from '@/paraglide/messages';

const tmdbImage = (size: string, file: string) => `https://image.tmdb.org/t/p/${size}${file}`;
const languageNames = new Intl.DisplayNames([getLocale()], { type: 'language' });
const ratingFmt = new Intl.NumberFormat(getLocale(), { minimumFractionDigits: 1, maximumFractionDigits: 1 });

/** What an image's text is in, and how TMDB's users rated it. */
function imageLabel(image: TMDBImage) {
  const language = image.language ? (languageNames.of(image.language) ?? image.language) : m.work_images_no_text();
  return image.votes > 0 ? `${language}${m.common_title_separator()}★ ${ratingFmt.format(image.rating)}` : language;
}

type ImagesDialogProps = { workId: number; open: boolean; onClose: () => void };

/** The admin's choice of a work's poster and backdrop from those TMDB has. */
export function ImagesDialog({ workId, open, onClose }: ImagesDialogProps) {
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-[760px]">
        <DialogHeader>
          <DialogTitle>{m.work_images_title()}</DialogTitle>
        </DialogHeader>
        {open && <Choices workId={workId} onDone={onClose} />}
      </DialogContent>
    </Dialog>
  );
}

function Choices({ workId, onDone }: { workId: number; onDone: () => void }) {
  const params = { params: { path: { id: workId } } };
  const { data, isPending, error } = $api.useQuery('get', '/admin/anime/works/{id}/images', params);
  const [poster, setPoster] = useState<string>();
  const [backdrop, setBackdrop] = useState<string>();
  const queryClient = useQueryClient();
  const done = {
    onSuccess: async () => {
      await invalidatePaths(queryClient, '/anime', '/admin/anime');
      onDone();
    },
  };
  const choose = $api.useMutation('put', '/admin/anime/works/{id}/images', done);
  const reset = $api.useMutation('delete', '/admin/anime/works/{id}/images', done);

  if (isPending) return <p className="text-subtle-foreground">{m.common_loading()}</p>;
  if (error) return <p className="text-destructive">{errorMessage(error)}</p>;
  if (data.posters.length === 0 && data.backdrops.length === 0) {
    return <p className="text-subtle-foreground">{m.work_images_none()}</p>;
  }

  const shownPoster = poster ?? data.poster;
  const shownBackdrop = backdrop ?? data.backdrop;
  const failed = choose.error ?? reset.error;
  const busy = choose.isPending || reset.isPending;

  return (
    <div className="flex flex-col gap-6">
      <div className="flex max-h-[60vh] flex-col gap-6 overflow-y-auto pr-1">
        <section className="flex flex-col gap-3">
          <h3 className="font-semibold">{m.work_images_poster()}</h3>
          <div className="grid grid-cols-[repeat(auto-fill,minmax(110px,1fr))] gap-3">
            <Choice selected={shownPoster === ''} label={m.work_images_bangumi()} onClick={() => setPoster('')}>
              {data.bangumiPoster ? (
                <img src={data.bangumiPoster} alt="" className="aspect-[2/3] w-full rounded-md object-cover" />
              ) : (
                <div className="aspect-[2/3] rounded-md bg-muted" />
              )}
            </Choice>
            {data.posters.map((p) => (
              <Choice
                key={p.file}
                selected={shownPoster === p.file}
                label={imageLabel(p)}
                onClick={() => setPoster(p.file)}
              >
                <img
                  src={tmdbImage('w185', p.file)}
                  alt=""
                  loading="lazy"
                  className="aspect-[2/3] w-full rounded-md object-cover"
                />
              </Choice>
            ))}
          </div>
        </section>
        <section className="flex flex-col gap-3">
          <h3 className="font-semibold">{m.work_images_backdrop()}</h3>
          <div className="grid grid-cols-[repeat(auto-fill,minmax(200px,1fr))] gap-3">
            <Choice selected={shownBackdrop === ''} label={m.work_images_no_backdrop()} onClick={() => setBackdrop('')}>
              <div className="aspect-video rounded-md bg-muted" />
            </Choice>
            {data.backdrops.map((b) => (
              <Choice
                key={b.file}
                selected={shownBackdrop === b.file}
                label={imageLabel(b)}
                onClick={() => setBackdrop(b.file)}
              >
                <img
                  src={tmdbImage('w300', b.file)}
                  alt=""
                  loading="lazy"
                  className="aspect-video w-full rounded-md object-cover"
                />
              </Choice>
            ))}
          </div>
        </section>
      </div>
      {failed && <p className="text-destructive">{errorMessage(failed)}</p>}
      <div className="flex items-center gap-2">
        {data.custom && (
          <Button variant="ghost" disabled={busy} onClick={() => reset.mutate(params)}>
            {m.work_images_reset()}
          </Button>
        )}
        <span className="flex-1" />
        <Button variant="outline" onClick={onDone}>
          {m.common_cancel()}
        </Button>
        <Button
          disabled={busy}
          onClick={() => choose.mutate({ ...params, body: { poster: shownPoster, backdrop: shownBackdrop } })}
        >
          {m.common_save()}
        </Button>
      </div>
    </div>
  );
}

type ChoiceProps = { selected: boolean; label: string; onClick: () => void; children: ReactNode };

function Choice({ selected, label, onClick, children }: ChoiceProps) {
  return (
    <Toggle
      pressed={selected}
      onPressedChange={onClick}
      className="flex cursor-pointer flex-col gap-1.5 rounded-lg p-1.5 text-left outline-2 -outline-offset-2 outline-transparent hover:bg-accent focus-visible:ring-3 focus-visible:ring-ring/50 data-pressed:outline-foreground"
    >
      {children}
      <span className="truncate text-[12.5px] text-subtle-foreground">{label}</span>
    </Toggle>
  );
}
