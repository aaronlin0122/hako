import { useEffect, useState } from 'react';
import { $api, errorMessage, type BangumiSubject, type PreviewFile } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { cn } from '@/lib/cn';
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

type Row = PreviewFile & { include: boolean; numberText: string };

type ChooseFilesProps = {
  subject: BangumiSubject;
  /** A source to read at once, from 待整理. */
  initialSource?: string;
  onBack: () => void;
  onStarted: (workId: number, jobId: number, title: string) => void;
};

/** The base name of a Windows or POSIX path. */
const baseName = (p: string) => p.slice(Math.max(p.lastIndexOf('\\'), p.lastIndexOf('/')) + 1);

/** Step 2: read a folder, check what each file is, choose how to bring it in. */
export function ChooseFiles({ subject, initialSource, onBack, onStarted }: ChooseFilesProps) {
  const [title, setTitle] = useState(subject.title);
  const [source, setSource] = useState(initialSource ?? '');
  const [rows, setRows] = useState<Row[]>([]);
  const [mode, setMode] = useState<Mode>('link');

  const preview = $api.useMutation('post', '/admin/anime/preview', {
    onSuccess: (p) => {
      setRows(p.files.map((f) => ({ ...f, include: !f.skip, numberText: f.number > 0 ? String(f.number) : '' })));
      setMode(p.inLibrary ? 'move' : p.lastMode);
    },
  });

  const chosen = rows.filter((r) => r.include);
  const numbers = chosen.map((r) => Number(r.numberText));
  const badNumber = numbers.some((n) => !(n > 0)) || new Set(numbers).size !== numbers.length;
  const totalBytes = chosen.reduce((sum, r) => sum + r.size, 0);

  const start = $api.useMutation('post', '/admin/anime/import', {
    onSuccess: (r) => onStarted(r.workId, r.jobId, title.trim() || subject.title),
  });

  const update = (i: number, patch: Partial<Row>) =>
    setRows((rs) => rs.map((r, j) => (j === i ? { ...r, ...patch } : r)));

  // A source handed over from 待整理 is read straight away.
  const { mutate } = preview;
  useEffect(() => {
    if (initialSource) mutate({ body: { source: initialSource, subjectId: subject.id, title: subject.title } });
  }, [initialSource, subject, mutate]);

  const p = preview.data;
  return (
    <div className="flex flex-col gap-8">
      <div className="flex items-center gap-4 rounded-lg bg-surface p-4">
        <div className="h-[72px] w-12 shrink-0 overflow-hidden rounded bg-hover">
          {subject.imageUrl && (
            <img src={subject.imageUrl} alt="" referrerPolicy="no-referrer" className="size-full object-cover" />
          )}
        </div>
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className="font-semibold">{subject.title}</span>
          <span className="text-[13px] text-fg-subtle">
            {[
              formatMonth(subject.airDate),
              subject.episodes > 0 ? m.anime_episodes({ count: subject.episodes }) : '',
              m.import_from_bangumi(),
            ]
              .filter(Boolean)
              .join(' · ')}
          </span>
        </div>
        <Button variant="ghost" size="sm" onClick={onBack}>
          {m.import_change_work()}
        </Button>
      </div>

      <form
        className="grid max-w-[880px] gap-4 md:grid-cols-[1fr_2fr_auto] md:items-start"
        onSubmit={(e) => {
          e.preventDefault();
          preview.mutate({ body: { source: source.trim(), subjectId: subject.id, title } });
        }}
      >
        <Field
          label={m.import_display_name()}
          hint={m.import_display_name_hint()}
          value={title}
          onValueChange={setTitle}
        />
        <Field
          label={m.import_source()}
          hint={m.import_source_hint()}
          mono
          placeholder={m.import_source_placeholder()}
          value={source}
          onValueChange={setSource}
          error={preview.isError ? errorMessage(preview.error) : undefined}
        />
        <Button
          type="submit"
          variant="outline"
          disabled={!source.trim() || preview.isPending}
          className="h-11 md:mt-[27px]"
        >
          {preview.isPending ? m.common_loading() : p ? m.common_reread() : m.common_read()}
        </Button>
      </form>

      {p && (
        <>
          <section className="flex flex-col gap-3">
            <div className="flex items-baseline gap-3">
              <h2 className="font-semibold">{m.import_result()}</h2>
              <span className="text-fg-subtle">
                {m.import_result_count({
                  total: rows.length,
                  chosen: chosen.length,
                  skipped: rows.length - chosen.length,
                })}
              </span>
            </div>
            <div className="overflow-x-auto">
              <table className="w-full min-w-[760px] border-collapse text-left">
                <thead>
                  <tr className="border-b border-line text-[13px] text-fg-subtle">
                    <th className="w-10 py-2.5 font-medium">
                      <span className="sr-only">{m.import_include()}</span>
                    </th>
                    <th className="py-2.5 font-medium">{m.import_col_file()}</th>
                    <th className="w-28 py-2.5 font-medium">{m.import_col_episode()}</th>
                    <th className="py-2.5 font-medium">{m.import_col_subtitles()}</th>
                    <th className="w-24 py-2.5 text-right font-medium">{m.import_col_size()}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((r, i) => (
                    <tr key={r.source} className={cn('border-b border-line-soft', !r.include && 'text-fg-subtle')}>
                      <td className="py-2.5">
                        <input
                          type="checkbox"
                          aria-label={m.import_include_file({ name: baseName(r.source) })}
                          checked={r.include}
                          onChange={(e) => update(i, { include: e.target.checked })}
                          className="size-4 accent-primary"
                        />
                      </td>
                      <td className="py-2.5 pr-4">
                        <div className="flex flex-col">
                          <span className="font-mono text-[13px] break-all">{baseName(r.source)}</span>
                          {r.reason && <span className="text-[12.5px] text-accent">{reasonLabel[r.reason]}</span>}
                        </div>
                      </td>
                      <td className="py-2.5">
                        <input
                          inputMode="decimal"
                          aria-label={m.import_episode_of({ name: baseName(r.source) })}
                          value={r.numberText}
                          placeholder="—"
                          onChange={(e) => update(i, { numberText: e.target.value, include: true })}
                          className="h-8 w-20 rounded-md border border-line bg-bg px-2 tabular-nums outline-none focus:border-fg"
                        />
                      </td>
                      <td className="py-2.5 pr-4 text-[13px]">{r.subtitle ? baseName(r.subtitle) : '—'}</td>
                      <td className="py-2.5 text-right text-[13px] tabular-nums">{formatBytes(r.size)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {badNumber && chosen.length > 0 && (
              <p role="alert" className="text-accent">
                {m.import_bad_number()}
              </p>
            )}
          </section>

          <ModePicker
            mode={mode}
            onChange={setMode}
            sameVolume={p.sameVolume}
            totalBytes={totalBytes}
            freeBytes={p.freeBytes}
            fileCount={chosen.length}
            target={`anime/${p.folder}/Season 01`}
            inLibrary={p.inLibrary}
          />

          {start.isError && (
            <p role="alert" className="text-accent">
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
                    title: title.trim(),
                    source: source.trim(),
                    mode,
                    items: chosen.map((r) => ({
                      source: r.source,
                      number: Number(r.numberText),
                      subtitle: r.subtitle,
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
