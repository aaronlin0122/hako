import { Facts } from '@/components/ui/facts';
import { useCallback, useEffect, useRef, useState } from 'react';
import { $api, errorMessage, type MangaImportPreview, type PreviewVolume } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Checkbox } from '@/components/ui/checkbox';
import { Label } from '@/components/ui/label';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { TextField } from '@/components/ui/text-field';
import { cn } from 'cn';
import { formatBytes, formatMonth } from '@/lib/format';
import { ModePicker, type Mode } from '../ModePicker';
import type { Book } from './ChooseBook';
import { m } from '@/paraglide/messages';

const reasonLabel: Record<PreviewVolume['reason'], string> = {
  duplicate: m.manga_import_reason_duplicate(),
  already_have: m.manga_import_reason_already_have(),
  rar_parts: m.manga_import_reason_rar_parts(),
  '': '',
};

const formatLabel: Record<PreviewVolume['format'], string> = {
  zip: 'ZIP',
  rar: 'RAR',
  '7z': '7Z',
  folder: m.manga_import_format_folder(),
  pdf: 'PDF',
  epub: 'EPUB',
};

type Row = PreviewVolume & { include: boolean; numberText: string };

type ChooseVolumesProps = {
  book: Book;
  /** The folder or volume chosen in step 1. */
  source: string;
  /** Set instead when a folder in the library becomes the series where it is: its path from the root. */
  here?: string;
  /** The friend who uploaded it marked it R18. */
  markR18: boolean;
  onBack: () => void;
  onStarted: (mangaId: number, jobId: number, title: string) => void;
};

/** A volume's number as typed: blank for none, which sorts it by name; undefined when it is no number. */
function parseNumber(text: string): number | undefined {
  if (!text.trim()) return 0;
  const n = Number(text);
  return n > 0 && n <= 999 ? n : undefined;
}

/** Step 3: check each volume's number and choose how to bring them in. */
export function ChooseVolumes({ book, source, here, markR18, onBack, onStarted }: ChooseVolumesProps) {
  const from = here ? { here } : { source };
  const [title, setTitle] = useState<string | undefined>(book.id === 0 ? book.title : undefined);
  // Until changed: the uploader's mark, or the series' own.
  const [r18, setR18] = useState<boolean>();
  const [rows, setRows] = useState<Row[]>([]);
  const [mode, setMode] = useState<Mode>('link');

  const renamed = useRef(false);
  // The last preview that came, kept while a new name is asked about: the
  // table and the import button stay instead of going while it is answered.
  const [p, setP] = useState<MangaImportPreview>();
  // Only the last preview asked for counts: one for an earlier name that
  // answers late does not show its folder.
  const asked = useRef<object>(undefined);
  const preview = $api.useMutation('post', '/admin/manga/preview', {
    onSuccess: (p, vars) => {
      if (vars !== asked.current) return;
      setP(p);
      // A new name only moves the folder: the rows and mode chosen stay.
      if (!renamed.current) {
        setRows(p.volumes.map((v) => ({ ...v, include: !v.skip, numberText: v.number > 0 ? String(v.number) : '' })));
        setMode(p.inLibrary ? 'move' : p.lastMode);
      }
      setTitle((t) => t ?? p.title);
    },
  });

  const chosen = rows.filter((r) => r.include);
  const numbers = chosen.map((r) => parseNumber(r.numberText));
  const given = numbers.filter((n): n is number => n !== undefined && n > 0);
  const badNumber = numbers.includes(undefined) || new Set(given).size !== given.length;
  const totalBytes = chosen.reduce((sum, r) => sum + r.size, 0);

  const start = $api.useMutation('post', '/admin/manga/import', {
    onSuccess: (r) => onStarted(r.mangaId, r.jobId, title?.trim() || p?.title || book.title),
  });

  const update = (i: number, patch: Partial<Row>) =>
    setRows((rs) => rs.map((r, j) => (j === i ? { ...r, ...patch } : r)));

  // The volumes are read straight away; a new name only changes the folder.
  const { mutate } = preview;
  const ask = useCallback(
    (body: Parameters<typeof mutate>[0]['body']) => {
      const vars = { body };
      asked.current = vars;
      mutate(vars);
    },
    [mutate],
  );
  useEffect(() => {
    ask({ ...(here ? { here } : { source }), subjectId: book.id, ...(book.id === 0 && { title: book.title }) });
  }, [source, here, book, ask]);

  return (
    <div className="flex flex-col gap-8">
      <div className="flex items-center gap-4 rounded-lg bg-muted p-4">
        <div className="h-[72px] w-12 shrink-0 overflow-hidden rounded bg-accent">
          {book.imageUrl && (
            <img src={book.imageUrl} alt="" referrerPolicy="no-referrer" className="size-full object-cover" />
          )}
        </div>
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className="font-semibold">{book.title}</span>
          <span className="text-[13px] text-subtle-foreground">
            <Facts
              items={
                book.id === 0
                  ? [m.manga_import_no_book()]
                  : [
                      book.authors.join(m.list_separator()),
                      formatMonth(book.date),
                      book.volumes > 0 && m.manga_volume_count({ count: book.volumes }),
                    ]
              }
            />
          </span>
        </div>
        <Button variant="ghost" size="sm" onClick={onBack}>
          {m.manga_import_change_book()}
        </Button>
      </div>

      <div className="flex max-w-[440px] flex-col gap-4">
        <TextField
          label={m.import_display_name()}
          value={title ?? ''}
          disabled={title === undefined}
          onValueChange={setTitle}
          onBlur={() => {
            if (p && title?.trim() && title.trim() !== p.title) {
              renamed.current = true;
              ask({ ...from, subjectId: book.id, title: title.trim() });
            }
          }}
        />
        {preview.isPending && !p && <p className="text-subtle-foreground">{m.common_loading()}</p>}
        {preview.isError && (
          <p role="alert" className="text-destructive">
            {errorMessage(preview.error)}
          </p>
        )}
        {p && (
          <div className="flex flex-col gap-1">
            {/* A series already in the library keeps its mark: it is changed where the series is edited. */}
            <Label className="cursor-pointer gap-2.5 font-normal">
              <Checkbox
                checked={p.mangaId ? p.r18 : (r18 ?? (markR18 || p.r18))}
                disabled={p.mangaId > 0}
                onCheckedChange={setR18}
              />
              {m.resource_r18()}
            </Label>
            <p className="pl-[26px] text-[13px] text-subtle-foreground">
              {p.mangaId ? m.manga_import_r18_existing() : m.resource_r18_hint()}
            </p>
          </div>
        )}
      </div>

      {p && (
        <>
          <section className="flex flex-col gap-3">
            <div className="flex items-baseline gap-3">
              <h2 className="font-semibold">{m.import_result()}</h2>
              <span className="text-subtle-foreground">
                {m.manga_import_result_count({
                  total: rows.length,
                  chosen: chosen.length,
                  skipped: rows.length - chosen.length,
                })}
              </span>
            </div>
            {/* On a phone the file and its number fit side by side; the rest waits for a wider screen. */}
            <Table className="sm:min-w-[640px]">
              <TableHeader>
                <TableRow>
                  <TableHead className="w-10 py-2.5 font-medium">
                    <span className="sr-only">{m.import_include()}</span>
                  </TableHead>
                  <TableHead className="py-2.5 font-medium">{m.import_col_file()}</TableHead>
                  <TableHead className="w-28 py-2.5 font-medium">{m.manga_import_col_volume()}</TableHead>
                  <TableHead className="w-20 py-2.5 font-medium max-sm:hidden">{m.manga_import_col_format()}</TableHead>
                  <TableHead className="w-24 py-2.5 text-right font-medium max-sm:hidden">
                    {m.import_col_size()}
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((r, i) => (
                  <TableRow key={r.source} className={cn(!r.include && 'text-subtle-foreground')}>
                    <TableCell className="py-2.5">
                      <Checkbox
                        aria-label={m.import_include_file({ name: r.name })}
                        checked={r.include}
                        onCheckedChange={(include) => update(i, { include })}
                      />
                    </TableCell>
                    <TableCell className="py-2.5 pr-4">
                      <div className="flex flex-col">
                        <span className="font-mono text-[13px] wrap-anywhere">{r.name}</span>
                        {r.reason && <span className="text-[12.5px] text-primary">{reasonLabel[r.reason]}</span>}
                      </div>
                    </TableCell>
                    <TableCell className="py-2.5">
                      <Input
                        inputMode="decimal"
                        aria-label={m.manga_import_volume_of({ name: r.name })}
                        value={r.numberText}
                        placeholder="—"
                        onChange={(e) => update(i, { numberText: e.target.value, include: true })}
                        className="h-8 w-20 rounded-md bg-background px-2 tabular-nums"
                      />
                    </TableCell>
                    <TableCell className="py-2.5 text-[13px] max-sm:hidden">{formatLabel[r.format]}</TableCell>
                    <TableCell className="py-2.5 text-right text-[13px] tabular-nums max-sm:hidden">
                      {formatBytes(r.size)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            <p className="text-[13px] text-subtle-foreground">{m.manga_import_number_hint()}</p>
            {badNumber && chosen.length > 0 && (
              <p role="alert" className="text-destructive">
                {m.manga_import_bad_number()}
              </p>
            )}
          </section>

          {here ? (
            <p className="max-w-[720px] text-muted-foreground">{m.import_here_note({ folder: p.folder })}</p>
          ) : (
            <ModePicker
              mode={mode}
              onChange={setMode}
              sameVolume={p.sameVolume}
              linkable={p.linkable}
              totalBytes={totalBytes}
              freeBytes={p.freeBytes}
              fileCount={chosen.length}
              target={p.folder}
              inLibrary={p.inLibrary}
            />
          )}

          {start.isError && (
            <p role="alert" className="text-destructive">
              {errorMessage(start.error)}
            </p>
          )}
          <div className="flex gap-2">
            <Button variant="ghost" onClick={onBack}>
              {m.common_back()}
            </Button>
            <Button
              disabled={chosen.length === 0 || badNumber || start.isPending}
              onClick={() =>
                start.mutate({
                  body: {
                    subjectId: book.id,
                    title: title?.trim() ?? '',
                    ...(here ? { here } : { source, mode }),
                    items: chosen.map((r) => ({ source: r.source, number: parseNumber(r.numberText) ?? 0 })),
                    r18: !p.mangaId && (r18 ?? (markR18 || p.r18)),
                  },
                })
              }
            >
              {start.isPending ? m.common_preparing() : m.manga_import_submit({ count: chosen.length })}
            </Button>
          </div>
        </>
      )}
    </div>
  );
}
