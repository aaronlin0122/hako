import { buttonVariants } from '@/components/ui/button';
import type { ReactNode } from 'react';
import type { ResourceFile } from '@/api/client';
import { formatBytes } from '@/lib/format';
import { m } from '@/paraglide/messages';

/** The facts next to the cover: 大小, 檔案, 分享者, 新增. */
export function Facts({ rows }: { rows: [string, ReactNode][] }) {
  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
      {rows.map(([k, v]) => (
        <div key={k} className="contents">
          <dt className="text-fg-subtle">{k}</dt>
          <dd>{v}</dd>
        </div>
      ))}
    </dl>
  );
}

type FileListProps = {
  files: ResourceFile[];
  /** Where a file downloads from. */
  href: (f: ResourceFile) => string;
  /** Extra controls per file, e.g. delete. */
  actions?: (f: ResourceFile) => ReactNode;
};

/** Each file with its own download, which browsers can resume. */
export function FileList({ files, href, actions }: FileListProps) {
  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-lg font-semibold">{m.resource_files()}</h2>
      {files.length === 0 ? (
        <p className="text-fg-subtle">{m.resource_no_files()}</p>
      ) : (
        <ul className="flex flex-col divide-y divide-line-soft overflow-hidden rounded-2xl border border-line bg-raised">
          {files.map((f) => (
            <li key={f.id} className="flex items-center gap-4 px-4 py-3">
              <span className="min-w-0 flex-1 break-all">{f.name}</span>
              <span className="text-[13px] text-fg-subtle tabular-nums">{formatBytes(f.size)}</span>
              <a href={href(f)} download className={buttonVariants({ variant: 'outline', size: 'sm' })}>
                {m.resource_download()}
              </a>
              {actions?.(f)}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

export function Description({ text }: { text: string }) {
  if (!text) return null;
  return (
    <section className="flex flex-col gap-2">
      <h2 className="font-semibold">{m.resource_description()}</h2>
      <p className="leading-relaxed whitespace-pre-wrap text-fg-muted">{text}</p>
    </section>
  );
}

/** The link that saves every file as one ZIP. */
export function ZipLink({ href, disabled }: { href: string; disabled: boolean }) {
  if (disabled) return null;
  return (
    <a href={href} download className={buttonVariants()}>
      {m.resource_download_all()}
    </a>
  );
}
