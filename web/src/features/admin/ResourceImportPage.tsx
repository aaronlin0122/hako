import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useEffect, useState } from 'react';
import { $api, errorMessage, type Category } from '@/api/client';
import { jobQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { ProgressBar } from '@/components/ui/progress-bar';
import { formatBytes } from '@/lib/format';
import { ResourceForm, type ResourceFields } from '@/features/resources/ResourceForm';
import { ModePicker, type Mode } from './ModePicker';

type ResourceImportPageProps = {
  /** A source to read at once, from 待整理, and the category folder it was in. */
  source?: string;
  category?: Category;
};

/** Publish a file or folder already on this computer, without uploading it. */
export function ResourceImportPage({ source: initialSource, category = 'software' }: ResourceImportPageProps) {
  const [source, setSource] = useState(initialSource ?? '');
  const [mode, setMode] = useState<Mode>('link');
  const preview = $api.useMutation('post', '/admin/resources/preview', {
    onSuccess: (p) => p.inLibrary && setMode('move'),
  });
  const { mutate } = preview;
  useEffect(() => {
    if (initialSource) mutate({ body: { source: initialSource } });
  }, [initialSource, mutate]);
  const start = $api.useMutation('post', '/admin/resources/import');

  if (start.data) {
    return (
      <Progress
        resourceId={start.data.resourceId}
        jobId={start.data.jobId}
        onAgain={() => {
          start.reset();
          preview.reset();
          setSource('');
        }}
      />
    );
  }

  const p = preview.data;
  return (
    <div className="flex max-w-[880px] flex-col gap-8">
      <div className="flex flex-col gap-1">
        <h1 className="text-xl font-semibold">加入資源</h1>
        <p className="text-fg-subtle">把這台電腦上的檔案或資料夾直接放進資源區，不用經過瀏覽器上傳。</p>
      </div>
      <form
        className="flex items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          preview.mutate({ body: { source: source.trim() } });
        }}
      >
        <Field
          label="檔案或資料夾的位置"
          mono
          className="flex-1"
          placeholder="E:\Downloads\某個軟體"
          value={source}
          onValueChange={(v) => {
            setSource(v);
            preview.reset();
          }}
          error={preview.isError ? errorMessage(preview.error) : undefined}
        />
        <Button type="submit" variant="outline" className="h-11" disabled={!source.trim() || preview.isPending}>
          {preview.isPending ? '讀取中…' : '讀取'}
        </Button>
      </form>
      {p && (
        <>
          <p className="text-fg-muted">
            找到 {p.fileCount} 個檔案，共 {formatBytes(p.totalBytes)}。
          </p>
          <ModePicker
            mode={mode}
            onChange={setMode}
            sameVolume={p.sameVolume}
            totalBytes={p.totalBytes}
            freeBytes={p.freeBytes}
            fileCount={p.fileCount}
            target="files/分類/名稱"
            inLibrary={p.inLibrary}
          />
          <ResourceForm
            key={p.title}
            initial={{ title: p.title, category, description: '', note: '' }}
            withNote={false}
            submitLabel="加入資源區"
            pendingLabel="加入中…"
            onSubmit={(fields: ResourceFields) =>
              start.mutateAsync({ body: { source: source.trim(), mode, ...fields } })
            }
          />
        </>
      )}
    </div>
  );
}

function Progress({ resourceId, jobId, onAgain }: { resourceId: number; jobId: number; onAgain: () => void }) {
  const job = useQuery(jobQuery(jobId));
  const status = job.data?.status;
  const done = job.data?.doneUnits ?? 0;
  const total = job.data?.totalUnits ?? 0;
  return (
    <div className="flex max-w-[640px] flex-col gap-6">
      <p className="text-[15px]">
        {status === 'done'
          ? '已加入資源區。'
          : status === 'failed'
            ? '已加入資源區，但有些檔案沒有放進去。'
            : '已加入資源區，檔案正在背景放進去。'}
      </p>
      <div className="flex flex-col gap-2">
        <div className="flex justify-between text-fg-muted">
          <span>放進媒體庫</span>
          <span className="tabular-nums">
            {status === 'done' ? '完成' : total > 0 ? `${formatBytes(done)} / ${formatBytes(total)}` : '等待中'}
          </span>
        </div>
        <ProgressBar value={status === 'done' ? 1 : total > 0 ? done / total : 0} />
      </div>
      {job.data?.error && (
        <p role="alert" className="text-accent">
          {job.data.error}
        </p>
      )}
      <div className="flex gap-2">
        <Link
          to="/resources/$id"
          params={{ id: resourceId }}
          className="rounded-lg bg-primary px-4 py-2.5 font-medium text-on-primary hover:opacity-90"
        >
          打開資源頁
        </Link>
        <Button variant="ghost" onClick={onAgain}>
          再加入一個
        </Button>
      </div>
    </div>
  );
}
