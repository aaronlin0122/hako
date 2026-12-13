import type { components } from '@/api/schema.gen';
import { useTitle } from '@/components/ui/use-title';
import { formatBytes, formatDate, formatWhen } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { Cover } from './Cover';
import { Description, FactTable, FileList, ZipLink } from './ResourceInfo';

type SharedResourceProps = {
  token: string;
  resource: components['schemas']['SharedResource'];
  expiresAt: string | undefined;
  sharedBy: string | undefined;
};

/** A resource opened through a share link: its files to download. */
export function SharedResource({ token, resource: r, expiresAt, sharedBy }: SharedResourceProps) {
  useTitle(r.title);
  const base = `/api/s/${encodeURIComponent(token)}`;
  return (
    <>
      <div className="grid grid-cols-1 gap-8 md:grid-cols-[minmax(0,440px)_minmax(0,1fr)]">
        <Cover
          src={r.hasCover ? `${base}/cover` : undefined}
          category={r.category}
          // Shown to one who said they are an adult.
          r18={false}
          className="rounded-2xl shadow-card"
        />
        <div className="flex flex-col gap-6">
          <h1 className="text-[28px] leading-tight font-bold tracking-tight break-words md:text-[34px]">{r.title}</h1>
          <FactTable
            rows={[
              [m.fact_size(), formatBytes(r.sizeBytes)],
              [m.fact_files(), m.fact_files_count({ count: r.files.length })],
              [m.fact_uploader(), r.creatorName],
              // Only who made the link when that is someone else.
              ...(sharedBy && sharedBy !== r.creatorName ? [[m.fact_sharer(), sharedBy] as [string, string]] : []),
              ...(r.publishedAt ? [[m.fact_added(), formatWhen(r.publishedAt)] as [string, string]] : []),
            ]}
          />
          <div>
            <ZipLink href={`${base}/zip`} disabled={r.files.length === 0} />
          </div>
          {expiresAt && (
            <p className="text-[13px] text-subtle-foreground">{m.share_expires({ date: formatDate(expiresAt) })}</p>
          )}
          <Description text={r.description} />
        </div>
      </div>
      <FileList
        files={r.files}
        href={(f) => `${base}/files/${f.id}`}
        album={{ title: r.title, cover: r.hasCover ? `${base}/cover` : undefined }}
        isBook={r.category === 'book'}
        canDownload
      />
    </>
  );
}
