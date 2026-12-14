import { Download } from 'lucide-react';
import type { MangaDetail } from '@/api/client';
import { Logo } from '@/components/ui/logo';
import { formatDate } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { menuPlace, SeriesView } from './SeriesPage';

type SharedSeriesProps = {
  token: string;
  series: MangaDetail;
  expiresAt: string | undefined;
  sharedBy: string | undefined;
};

/** A series opened through a share link: to read, and to save if the link allows. */
export function SharedSeries({ token, series, expiresAt, sharedBy }: SharedSeriesProps) {
  const base = `/api/s/${encodeURIComponent(token)}`;
  return (
    <>
      <header className="absolute top-0 left-0 z-10 px-5 pt-6 md:px-10 md:pt-8">
        <Logo />
      </header>
      <SeriesView
        // Shown to one who said they are an adult.
        series={{ ...series, r18: false }}
        coverSrc={series.hasCover ? `${base}/cover` : undefined}
        read={(volumeId) => ({ to: '/s/$token/read/$volumeId', params: { token, volumeId } })}
        zip={`${base}/manga/zip`}
        menu={(v) =>
          series.canDownload && (
            <a
              href={`${base}/manga/volumes/${v.id}/download`}
              download
              aria-label={m.manga_download_volume()}
              title={m.manga_download_volume()}
              className={`${menuPlace} grid size-8 pointer-coarse:size-tap place-items-center rounded-full text-muted-foreground transition hover:bg-accent hover:text-foreground`}
            >
              <Download size={16} />
            </a>
          )
        }
        note={
          <p className="text-[13px] text-subtle-foreground">
            {[
              sharedBy && m.share_shared_by({ name: sharedBy }),
              !series.canDownload && m.share_read_only_note(),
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
