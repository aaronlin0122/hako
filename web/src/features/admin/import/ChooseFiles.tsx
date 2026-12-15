import { Facts } from '@/components/ui/facts';
import { useCallback, useEffect, useRef, useState } from 'react';
import { $api, errorMessage, type BangumiSubject, type ImportPreview, type PreviewFile } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Checkbox } from '@/components/ui/checkbox';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { TextField } from '@/components/ui/text-field';
import { cn } from 'cn';
import { formatBytes, formatMonth } from '@/lib/format';
import { ModePicker, type Mode } from '../ModePicker';
import { m } from '@/paraglide/messages';

const reasonLabel: Record<PreviewFile['reason'], string> = {
  extra: m.import_reason_extra(),
  unknown_number: m.import_reason_unknown_number(),
  duplicate: m.import_reason_duplicate(),
  already_have: m.import_reason_already_have(),
  '': '',
};

const metadataLabel = {
  tmdb: m.import_metadata_tmdb(),
  bangumi: m.import_metadata_bangumi(),
  bangumi_no_key: m.import_metadata_bangumi_no_key(),
};

type Row = PreviewFile & { include: boolean; numberText: string };

type ChooseFilesProps = {
  subject: BangumiSubject;
  /** The folder or video chosen in step 1. */
  source: string;
  /** Set instead when a folder in the library becomes the work where it is: its path from the root. */
  here?: string;
  onBack: () => void;
  onStarted: (workId: number, jobId: number, title: string) => void;
};

/** The base name of a Windows or POSIX path. */
const baseName = (p: string) => p.slice(Math.max(p.lastIndexOf('\\'), p.lastIndexOf('/')) + 1);

/** Step 3: check what each file is and choose how to bring it in. */
export function ChooseFiles({ subject, source, here, onBack, onStarted }: ChooseFilesProps) {
  const from = here ? { here } : { source };
  // The name hako suggests (TMDB's or Bangumi's) arrives with the preview.
  const [title, setTitle] = useState<string>();
  const [rows, setRows] = useState<Row[]>([]);
  const [mode, setMode] = useState<Mode>('link');

  const renamed = useRef(false);
  // The last preview that came, kept while a new name is asked about: the
  // table and the import button stay instead of going while it is answered.
  const [p, setP] = useState<ImportPreview>();
  // Only the last preview asked for counts: one for an earlier name that
  // answers late does not show its folder.
  const asked = useRef<object>(undefined);
  const preview = $api.useMutation('post', '/admin/anime/preview', {
    onSuccess: (p, vars) => {
      if (vars !== asked.current) return;
      setP(p);
      // A new name only moves the folder: the rows and mode chosen stay.
      if (!renamed.current) {
        setRows(p.files.map((f) => ({ ...f, include: !f.skip, numberText: f.number > 0 ? String(f.number) : '' })));
        setMode(p.inLibrary ? 'move' : p.lastMode);
      }
      setTitle((t) => t ?? p.title);
    },
  });

  const chosen = rows.filter((r) => r.include);
  const numbers = chosen.map((r) => Number(r.numberText));
  const badNumber = numbers.some((n) => !(n > 0)) || new Set(numbers).size !== numbers.length;
  const totalBytes = chosen.reduce((sum, r) => sum + r.size, 0);

  const start = $api.useMutation('post', '/admin/anime/import', {
    onSuccess: (r) => onStarted(r.workId, r.jobId, title?.trim() || p?.title || subject.title),
  });

  const update = (i: number, patch: Partial<Row>) =>
    setRows((rs) => rs.map((r, j) => (j === i ? { ...r, ...patch } : r)));

  // The files are read straight away; a new name only changes the folder.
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
    ask({ ...(here ? { here } : { source }), subjectId: subject.id });
  }, [source, here, subject, ask]);

  return (
    <div className="flex flex-col gap-8">
      <div className="flex items-center gap-4 rounded-lg bg-muted p-4">
        <div className="h-[72px] w-12 shrink-0 overflow-hidden rounded bg-accent">
          {subject.imageUrl && (
            <img src={subject.imageUrl} alt="" referrerPolicy="no-referrer" className="size-full object-cover" />
          )}
        </div>
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className="font-semibold">{subject.title}</span>
          <span className="text-[13px] text-subtle-foreground">
            <Facts
              items={[
                formatMonth(subject.airDate),
                subject.episodes > 0 && m.anime_episodes({ count: subject.episodes }),
                p && metadataLabel[p.metadata],
              ]}
            />
          </span>
        </div>
        <Button variant="ghost" size="sm" onClick={onBack}>
          {m.import_change_work()}
        </Button>
      </div>

      <div className="flex max-w-[440px] flex-col gap-4">
        <TextField
          label={m.import_display_name()}
          value={title ?? ''}
          maxLength={200}
          disabled={title === undefined}
          onValueChange={setTitle}
          onBlur={() => {
            if (p && title?.trim() && title.trim() !== p.title) {
              renamed.current = true;
              ask({ ...from, subjectId: subject.id, title: title.trim() });
            }
          }}
        />
        {preview.isPending && !p && <p className="text-subtle-foreground">{m.common_loading()}</p>}
        {preview.isError && (
          <p role="alert" className="text-destructive">
            {errorMessage(preview.error)}
          </p>
        )}
      </div>

      {p && (
        <>
          <section className="flex flex-col gap-3">
            <div className="flex items-baseline gap-3">
              <h2 className="font-semibold">{m.import_result()}</h2>
              <span className="text-subtle-foreground">
                {m.import_result_count({
                  total: rows.length,
                  chosen: chosen.length,
                  skipped: rows.length - chosen.length,
                })}
              </span>
            </div>
            {/* On a phone the file and its number fit side by side; the rest waits for a wider screen. */}
            <Table className="sm:min-w-[760px]">
              <TableHeader>
                <TableRow>
                  <TableHead className="w-10 py-2.5 font-medium">
                    <span className="sr-only">{m.import_include()}</span>
                  </TableHead>
                  <TableHead className="py-2.5 font-medium">{m.import_col_file()}</TableHead>
                  <TableHead className="w-28 py-2.5 font-medium">{m.import_col_episode()}</TableHead>
                  <TableHead className="py-2.5 font-medium max-sm:hidden">{m.import_col_subtitles()}</TableHead>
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
                        aria-label={m.import_include_file({ name: baseName(r.source) })}
                        checked={r.include}
                        onCheckedChange={(include) => update(i, { include })}
                      />
                    </TableCell>
                    <TableCell className="py-2.5 pr-4">
                      <div className="flex flex-col">
                        <span className="font-mono text-[13px] wrap-anywhere">{baseName(r.source)}</span>
                        {r.reason && <span className="text-[12.5px] text-primary">{reasonLabel[r.reason]}</span>}
                        {r.subtitles.map((sub) => (
                          <span key={sub} className="text-[12px] wrap-anywhere text-subtle-foreground sm:hidden">
                            {baseName(sub)}
                          </span>
                        ))}
                      </div>
                    </TableCell>
                    <TableCell className="py-2.5">
                      <Input
                        inputMode="decimal"
                        aria-label={m.import_episode_of({ name: baseName(r.source) })}
                        value={r.numberText}
                        placeholder="—"
                        onChange={(e) => update(i, { numberText: e.target.value, include: true })}
                        className="h-8 w-20 rounded-md bg-background px-2 tabular-nums"
                      />
                    </TableCell>
                    <TableCell className="py-2.5 pr-4 text-[13px] max-sm:hidden">
                      {r.subtitles.length > 0
                        ? r.subtitles.map((sub) => (
                            <span key={sub} className="block">
                              {baseName(sub)}
                            </span>
                          ))
                        : '—'}
                    </TableCell>
                    <TableCell className="py-2.5 text-right text-[13px] tabular-nums max-sm:hidden">
                      {formatBytes(r.size)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            {badNumber && chosen.length > 0 && (
              <p role="alert" className="text-destructive">
                {m.import_bad_number()}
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
              target={`${p.folder}/Season 01`}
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
                    subjectId: subject.id,
                    title: title?.trim() ?? '',
                    ...(here ? { here } : { source, mode }),
                    items: chosen.map((r) => ({
                      source: r.source,
                      number: Number(r.numberText),
                      subtitles: r.subtitles,
                    })),
                  },
                })
              }
            >
              {start.isPending ? m.common_preparing() : m.import_submit({ count: chosen.length })}
            </Button>
          </div>
        </>
      )}
    </div>
  );
}
