import { buttonVariants } from '@/components/ui/button';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useCallback, useEffect, useState } from 'react';
import { $api, errorMessage, failureMessage, isProblemCode, type Category } from '@/api/client';
import { invalidatePaths, jobQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Progress } from '@/components/ui/progress';
import { formatBytes } from '@/lib/format';
import { ResourceForm, type ResourceFields } from '@/features/resources/ResourceForm';
import { ModePicker, type Mode } from './ModePicker';
import { PathPicker } from './PathPicker';
import { m } from '@/paraglide/messages';
import { pageTitle } from '@/components/ui/headings';
import { jobProgress } from './jobProgress';

type ResourceImportPageProps = {
  /** A source to read at once, from 待整理, and the category folder it was in. */
  source?: string;
  category?: Category;
};

/** Publish a file or folder already on this computer, without uploading it. */
export function ResourceImportPage({ source: initialSource, category = 'software' }: ResourceImportPageProps) {
  const [source, setSource] = useState(initialSource ?? '');
  const [picking, setPicking] = useState(false);
  const [mode, setMode] = useState<Mode>('link');
  const preview = $api.useMutation('post', '/admin/resources/preview');
  const { mutate } = preview;
  // Given to mutate, not the hook, so only the last path picked sets the
  // mode: an earlier preview answering late does not. From the library only
  // a move; leaving it, not a move kept from before; to a drive without
  // links, a copy.
  const check = useCallback(
    (path: string) =>
      mutate(
        { body: { source: path } },
        {
          onSuccess: (p) =>
            setMode((was) => {
              if (p.inLibrary) return 'move';
              const mode = was === 'move' ? 'link' : was;
              return mode === 'link' && !p.linkable ? 'copy' : mode;
            }),
        },
      ),
    [mutate],
  );
  useEffect(() => {
    if (initialSource) check(initialSource);
  }, [initialSource, check]);
  const start = $api.useMutation('post', '/admin/resources/import');

  if (start.data) {
    return (
      <ImportStatus
        resourceId={start.data.resourceId}
        jobId={start.data.jobId}
        onAgain={() => {
          start.reset();
          preview.reset();
          setMode('link');
          setSource('');
          setPicking(true);
        }}
      />
    );
  }

  const p = preview.data;
  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col gap-1">
        <h1 className={pageTitle}>{m.admin_tab_resources()}</h1>
        <p className="text-subtle-foreground">{m.resource_import_intro()}</p>
      </div>
      <div className="flex flex-col items-start gap-2">
        <div className="flex w-full items-center gap-3">
          <Button variant={source ? 'outline' : 'default'} onClick={() => setPicking(true)}>
            {source ? m.import_source_change() : m.picker_browse()}
          </Button>
          {source && <span className="min-w-0 flex-1 truncate font-mono text-[13px]">{source}</span>}
        </div>
        {preview.isPending && <p className="text-subtle-foreground">{m.common_loading()}</p>}
        {preview.isError && (
          <p role="alert" className="text-destructive">
            {errorMessage(preview.error)}
          </p>
        )}
      </div>
      <PathPicker
        open={picking}
        onClose={() => setPicking(false)}
        onChoose={(path) => {
          setPicking(false);
          setSource(path);
          check(path);
        }}
        accept="any"
        title={m.resource_import_pick_title()}
      />
      {p && (
        <>
          <p className="text-muted-foreground">
            {m.resource_import_found({ count: p.fileCount, size: formatBytes(p.totalBytes) })}
          </p>
          <ModePicker
            mode={mode}
            onChange={setMode}
            sameVolume={p.sameVolume}
            linkable={p.linkable}
            totalBytes={p.totalBytes}
            freeBytes={p.freeBytes}
            fileCount={p.fileCount}
            target={m.resource_import_target()}
            inLibrary={p.inLibrary}
          />
          <ResourceForm
            key={p.title}
            initial={{ title: p.title, category, description: '', note: '', r18: false }}
            withNote={false}
            submitLabel={m.resource_import_submit()}
            pendingLabel={m.resource_import_submitting()}
            onSubmit={(fields: ResourceFields) => start.mutateAsync({ body: { source, mode, ...fields } })}
          />
        </>
      )}
    </div>
  );
}

function ImportStatus({ resourceId, jobId, onAgain }: { resourceId: number; jobId: number; onAgain: () => void }) {
  const job = useQuery(jobQuery(jobId));
  const queryClient = useQueryClient();
  const status = job.data?.status;
  useEffect(() => {
    if (status === 'done' || status === 'failed')
      void invalidatePaths(queryClient, '/resources', '/admin/inbox', '/admin/attention');
  }, [status, queryClient]);
  const done = job.data?.doneUnits ?? 0;
  const total = job.data?.totalUnits ?? 0;
  return (
    <div className="flex max-w-[640px] flex-col gap-6">
      <p className="text-[15px]">
        {status === 'done'
          ? m.resource_import_done()
          : status === 'failed'
            ? m.resource_import_failed()
            : m.resource_import_running()}
      </p>
      <div className="flex flex-col gap-2">
        <div className="flex justify-between text-muted-foreground">
          <span>{m.progress_placing()}</span>
          <span className="tabular-nums">
            {status === 'done'
              ? m.common_done()
              : total > 0
                ? jobProgress('resource.import', done, total)
                : m.progress_waiting()}
          </span>
        </div>
        <Progress
          aria-label={m.common_import_progress()}
          value={(status === 'done' ? 1 : total > 0 ? done / total : 0) * 100}
        />
      </div>
      {job.data?.error && (
        <p role="alert" className="text-destructive">
          {failureMessage(job.data.error)}
        </p>
      )}
      {isProblemCode(job.error, 'job_not_found') && (
        <p role="alert" className="text-destructive">
          {errorMessage(job.error)}
        </p>
      )}
      <div className="flex gap-2">
        <Link to="/resources/$id" params={{ id: resourceId }} className={buttonVariants()}>
          {m.resource_import_open()}
        </Link>
        <Button variant="ghost" onClick={onAgain}>
          {m.resource_import_again()}
        </Button>
      </div>
    </div>
  );
}
