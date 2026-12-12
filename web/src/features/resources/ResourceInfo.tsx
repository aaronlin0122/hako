import { Button, buttonVariants } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Card } from '@/components/ui/card';
import { Pills } from '@/components/ui/pills';
import { AudioLines, BookOpen, BookOpenText, Play } from 'lucide-react';
import { cn } from 'cn';
import { useState, type ReactNode } from 'react';
import type { ResourceFile } from '@/api/client';
import { formatBytes, formatPercent } from '@/lib/format';
import { linkParts } from '@/lib/text';
import { m } from '@/paraglide/messages';
import { fileIcon } from './fileKind';
import { FileGrid } from './FileGrid';
import { FileName, useFilePreview } from './FilePreview';
import type { Album } from './AudioBar';
import { readThrough } from './reading';

/** The facts next to the cover: 大小, 檔案, 分享者, 新增. */
export function FactTable({ rows }: { rows: [string, ReactNode][] }) {
  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
      {rows.map(([k, v]) => (
        <div key={k} className="contents">
          <dt className="text-subtle-foreground">{k}</dt>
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
  /** The resource, as the lock screen shows its music. */
  album?: Album;
  /** The text, by id, the page opens reading. */
  reading?: number | undefined;
  /** Whether the resource is a book, its texts what it is. */
  isBook?: boolean;
  /** Whether the viewer may save the files; without, they are only shown. */
  canDownload: boolean;
};

/** A text's name in a button: 「卷2/第7話.txt」 reads 「第7話」. */
function bookName(name: string): string {
  return name.slice(name.lastIndexOf('/') + 1).replace(/\.[^.]+$/, '');
}

/** Past this many files the list can be filtered. */
const filterFrom = 12;

/** From this many pictures the files can be shown as thumbnails. */
const gridFrom = 4;

/** From this many tracks the files can be played one after another. */
const albumFrom = 2;

/** Each file with its own download, which browsers can resume, for those who may save them. */
export function FileList({ files, href, actions, album, reading, isBook, canDownload }: FileListProps) {
  const [filter, setFilter] = useState('');
  const preview = useFilePreview(files, href, { album, reading, isBook, canDownload });
  const pictures = files.filter((f) => f.preview === 'image').length;
  const canGrid = pictures >= gridFrom;
  const tracks = files.filter((f) => f.preview === 'audio').length;
  // Mostly pictures, as an art book: thumbnails first, unless the list is being edited.
  const [layout, setLayout] = useState<'list' | 'grid'>(() =>
    canGrid && pictures * 2 >= files.length && !actions ? 'grid' : 'list',
  );
  const grid = canGrid && layout === 'grid';
  const q = filter.trim().toLowerCase();
  const shown = q ? files.filter((f) => f.name.toLowerCase().includes(q)) : files;
  // Read afresh at each render, so closing a text shows how far it got.
  const through = readThrough(files.map(href));
  return (
    <section className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-3">
        <h2 className="text-lg font-semibold">
          {m.resource_files()}
          {files.length > 0 && (
            <span className="ml-2 text-base font-normal text-subtle-foreground tabular-nums">{files.length}</span>
          )}
        </h2>
        <span className="flex-1" />
        {preview.novel && (
          <Button variant="outline" size="sm" onClick={preview.novel.read}>
            <BookOpenText aria-hidden />
            {!preview.novel.left
              ? m.resource_read()
              : preview.novel.name
                ? m.resource_read_on_file({ name: bookName(preview.novel.name) })
                : m.resource_read_on()}
          </Button>
        )}
        {tracks >= albumFrom && preview.playing === undefined && (
          <Button variant="outline" size="sm" onClick={preview.playAll}>
            <Play aria-hidden />
            {m.resource_play_all()}
          </Button>
        )}
        {canGrid && (
          <Button variant="outline" size="sm" onClick={preview.pictures.read}>
            <BookOpen aria-hidden />
            {preview.pictures.place > 0
              ? m.resource_pictures_resume({ number: preview.pictures.place + 1 })
              : m.resource_pictures_read()}
          </Button>
        )}
        {canGrid && (
          <Pills
            label={m.resource_files_view()}
            options={[
              { value: 'list', label: m.resource_files_list() },
              { value: 'grid', label: m.resource_files_grid() },
            ]}
            value={layout}
            onChange={setLayout}
          />
        )}
        {files.length > filterFrom && (
          <Input
            type="search"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder={m.resource_files_filter()}
            aria-label={m.resource_files_filter()}
            className="h-9 sm:w-56"
          />
        )}
      </div>
      {files.length === 0 ? (
        <p className="text-subtle-foreground">{m.resource_no_files()}</p>
      ) : shown.length === 0 ? (
        <p className="text-subtle-foreground">{m.resource_files_none_match()}</p>
      ) : grid ? (
        <FileGrid
          files={shown}
          href={href}
          onOpen={preview.open}
          left={preview.pictures.left}
          canDownload={canDownload}
        />
      ) : (
        <Card render={<ul />} variant="list">
          {shown.map((f) => {
            const far = through.get(href(f));
            const playing = preview.playing === f.id;
            const Icon = playing ? AudioLines : fileIcon(f.name);
            return (
              <li key={f.id} className="flex items-center gap-4 px-4 py-3">
                <Icon
                  size={18}
                  aria-hidden
                  className={cn('-mr-1 shrink-0', playing ? 'text-primary' : 'text-subtle-foreground')}
                />
                {far === undefined ? (
                  <FileName file={f} onOpen={preview.open} className="min-w-0 flex-1 break-all" />
                ) : (
                  <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                    <FileName file={f} onOpen={preview.open} className="break-all" />
                    <span className="text-[13px] text-subtle-foreground tabular-nums">
                      {m.resource_read_through({ percent: formatPercent(far) })}
                    </span>
                  </span>
                )}
                <span className="text-[13px] text-subtle-foreground tabular-nums">{formatBytes(f.size)}</span>
                {canDownload && (
                  <a href={href(f)} download className={buttonVariants({ variant: 'outline', size: 'sm' })}>
                    {m.resource_download()}
                  </a>
                )}
                {actions?.(f)}
              </li>
            );
          })}
        </Card>
      )}
      {preview.viewers}
    </section>
  );
}

export function Description({ text }: { text: string }) {
  if (!text) return null;
  return (
    <section className="flex flex-col gap-2">
      <h2 className="font-semibold">{m.resource_description()}</h2>
      <p className="leading-relaxed break-words whitespace-pre-wrap text-muted-foreground">
        {linkParts(text).map((part, i) =>
          part.href ? (
            <a
              key={i}
              href={part.href}
              target="_blank"
              rel="noopener noreferrer"
              className="text-foreground underline underline-offset-4 hover:text-primary"
            >
              {part.text}
            </a>
          ) : (
            part.text
          ),
        )}
      </p>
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
