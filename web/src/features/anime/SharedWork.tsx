import { Download } from 'lucide-react';
import type { WorkDetail } from '@/api/client';
import { Logo } from '@/components/ui/logo';
import { formatDate } from '@/lib/format';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';
import { WorkView } from './WorkPage';

type SharedWorkProps = {
  token: string;
  work: WorkDetail;
  expiresAt: string | undefined;
  sharedBy: string | undefined;
};

/** A work opened through a share link: to watch, and to save if the link allows. */
export function SharedWork({ token, work, expiresAt, sharedBy }: SharedWorkProps) {
  const base = `/api/s/${encodeURIComponent(token)}`;
  return (
    <>
      <header className="absolute top-0 left-0 z-10 px-5 pt-6 md:px-10 md:pt-8">
        <Logo />
      </header>
      <WorkView
        // Shown to one who said they are an adult.
        work={{ ...work, r18: false }}
        backdrop={`${base}/anime/backdrop`}
        poster={`${base}/cover`}
        thumbnail={(id) => `${base}/anime/episodes/${id}/thumbnail`}
        watch={(id, t) => ({ to: '/s/$token/watch/$episodeId', params: { token, episodeId: id }, search: { t } })}
        zip={`${base}/anime/zip`}
        menu={(e, _first, className) =>
          work.canDownload && (
            <a
              href={`${base}/anime/episodes/${e.id}/download`}
              download
              aria-label={m.anime_download_episode()}
              title={m.anime_download_episode()}
              className={cn(
                'grid size-8 pointer-coarse:size-tap place-items-center rounded-full bg-scrim/60 text-on-scrim backdrop-blur hover:bg-scrim/80',
                className,
              )}
            >
              <Download size={16} />
            </a>
          )
        }
        note={
          <p className="text-[13px] text-subtle-foreground">
            {[
              sharedBy && m.share_shared_by({ name: sharedBy }),
              !work.canDownload && m.share_read_only_note(),
              expiresAt && m.share_expires({ date: formatDate(expiresAt) }),
            ]
              .filter(Boolean)
              .join(' ')}
          </p>
        }
      />
    </>
  );
}
