import { invalidatePaths } from '@/api/queries';
import { Card } from '@/components/ui/card';
import { cn } from 'cn';
import { useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useLocation } from '@tanstack/react-router';
import { type ReactNode, useEffect, useState } from 'react';
import { $api, errorMessage, failureMessage } from '@/api/client';
import { Button, buttonVariants } from '@/components/ui/button';
import { Progress } from '@/components/ui/progress';
import { TextField } from '@/components/ui/text-field';
import { formatBytes, formatWhen } from '@/lib/format';
import { BackupStatus } from './BackupStatus';
import { NetworkSection } from './NetworkSection';
import { PathPicker } from './PathPicker';
import { SecuritySection } from './SecuritySection';
import { TmdbSection } from './TmdbSection';
import { UpdateStatus, UpdateToken } from './UpdateStatus';
import { m } from '@/paraglide/messages';
import { useAttentionAfter } from './use-attention-after';
import { ffmpegQuery } from './settingsQueries';
import { pageTitle, sectionTitle } from '@/components/ui/headings';

const panel = 'p-5 shadow-card md:p-6';

const sections = [
  { id: 'library', label: m.settings_library },
  { id: 'tmdb', label: m.tmdb_title },
  { id: 'network', label: m.network_title },
  { id: 'security', label: m.security_title },
  { id: 'system', label: m.settings_system },
];

export function SettingsPage() {
  // A link to one section, such as from 總覽, lands on it once it is drawn.
  const hash = useLocation({ select: (l) => l.hash });
  useEffect(() => {
    if (hash) document.getElementById(hash)?.scrollIntoView();
  }, [hash]);
  return (
    <div className="flex min-w-0 flex-col gap-5 [&>[id]]:scroll-mt-24">
      <h1 className={pageTitle}>{m.admin_tab_settings()}</h1>
      <nav aria-label={m.settings_sections()} className="flex flex-wrap gap-2">
        {sections.map((s) => (
          <a key={s.id} href={`#${s.id}`} className={buttonVariants({ variant: 'outline', size: 'sm' })}>
            {s.label()}
          </a>
        ))}
      </nav>
      <Card id="library" className={panel}>
        <LibrarySection />
      </Card>
      <Card id="tmdb" className={panel}>
        <TmdbSection />
      </Card>
      <Card id="network" className={panel}>
        <NetworkSection />
      </Card>
      <Card id="security" className={panel}>
        <SecuritySection />
      </Card>
      <Card render={<section />} id="system" className={cn(panel, 'flex flex-col gap-2')}>
        <h2 className={sectionTitle}>{m.settings_system()}</h2>
        <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-6 gap-y-2 text-muted-foreground md:grid-cols-[120px_minmax(0,1fr)] md:gap-x-0">
          <dt>{m.settings_version()}</dt>
          <dd>
            <UpdateStatus />
          </dd>
          <UpdateToken />
          <dt>{m.settings_backup()}</dt>
          <dd>
            <BackupStatus />
          </dd>
          <dt>{m.settings_ffmpeg()}</dt>
          <dd>
            <FFmpegStatus />
          </dd>
          <dt>{m.settings_data_folder()}</dt>
          <dd>
            <DataFolder />
          </dd>
        </dl>
      </Card>
    </div>
  );
}

/** Where hako keeps its own files, which grow with the library, and the space left there. */
function DataFolder() {
  const { data } = useQuery($api.queryOptions('get', '/admin/data-folder'));
  if (!data) return null;
  return (
    <div className="flex flex-col items-start gap-1">
      <span className="font-mono text-[13px] break-all text-foreground">{data.path}</span>
      {data.freeBytes > 0 && <span>{m.settings_free({ size: formatBytes(data.freeBytes) })}</span>}
      <p className="text-[13px] text-subtle-foreground">{m.settings_data_folder_hint()}</p>
    </div>
  );
}

/** The ffmpeg version, a download under way, and a newer build to install. */
function FFmpegStatus() {
  const { data: ffmpeg } = useSuspenseQuery(ffmpegQuery);
  const queryClient = useQueryClient();
  useAttentionAfter(Number(ffmpeg.state === 'downloading'));
  const update = $api.useMutation('post', '/admin/ffmpeg/update', {
    onSuccess: (data) => {
      queryClient.setQueryData(ffmpegQuery.queryKey, data);
      void invalidatePaths(queryClient, '/admin/attention');
    },
  });

  let state: ReactNode;
  switch (ffmpeg.state) {
    case 'downloading':
      state =
        ffmpeg.total > 0
          ? m.settings_ffmpeg_downloading({ done: formatBytes(ffmpeg.done), total: formatBytes(ffmpeg.total) })
          : m.settings_ffmpeg_downloading_size_unknown({ done: formatBytes(ffmpeg.done) });
      break;
    case 'missing':
      state = ffmpeg.managed ? m.settings_ffmpeg_missing() : m.settings_ffmpeg_missing_manual();
      break;
    default:
      state = ffmpeg.version ? (
        <span className="font-mono text-[13px]">{ffmpeg.version}</span>
      ) : ffmpeg.managed ? (
        m.settings_ffmpeg_not_installed()
      ) : (
        m.settings_ffmpeg_installed_manual()
      );
  }
  const canInstall = ffmpeg.managed && ffmpeg.state !== 'downloading' && (ffmpeg.update || ffmpeg.state === 'failed');

  return (
    <div className="flex flex-col items-start gap-2">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-foreground">
        {state}
        {ffmpeg.update && ffmpeg.state !== 'downloading' && (
          <span className="text-primary">{m.settings_ffmpeg_new_build()}</span>
        )}
      </div>
      {ffmpeg.state === 'downloading' && ffmpeg.total > 0 && (
        <Progress
          aria-label={m.common_download_progress()}
          className="h-1.5 max-w-[320px] **:data-[slot=progress-indicator]:bg-foreground"
          value={(ffmpeg.done / ffmpeg.total) * 100}
        />
      )}
      {ffmpeg.error && ffmpeg.state !== 'downloading' && (
        <p className="text-destructive">{failureMessage(ffmpeg.error)}</p>
      )}
      {update.isError && <p className="text-destructive">{errorMessage(update.error)}</p>}
      {canInstall && (
        <Button size="sm" disabled={update.isPending} onClick={() => update.mutate({})}>
          {ffmpeg.update ? m.settings_ffmpeg_update() : m.settings_ffmpeg_retry()}
        </Button>
      )}
      {ffmpeg.checkedAt && (
        <p className="text-[13px] text-subtle-foreground">
          {m.settings_ffmpeg_checked({ when: formatWhen(ffmpeg.checkedAt) })}
        </p>
      )}
    </div>
  );
}

function LibrarySection() {
  const libraryQuery = $api.queryOptions('get', '/admin/library');
  const { data: library } = useSuspenseQuery(libraryQuery);
  const [root, setRoot] = useState(library.root);
  const [picking, setPicking] = useState(false);
  const queryClient = useQueryClient();
  const save = $api.useMutation('put', '/admin/library', {
    onSuccess: (data) => {
      queryClient.setQueryData(libraryQuery.queryKey, data);
      setRoot(data.root);
      // Every list, count and badge reads from the library.
      void queryClient.invalidateQueries();
    },
  });
  const changed = root.trim() !== library.root;

  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className={sectionTitle}>{m.settings_library()}</h2>
        <p className="text-subtle-foreground">{m.settings_library_intro()}</p>
      </div>
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate({ body: { root: root.trim() } });
        }}
      >
        <TextField
          label={m.settings_root()}
          mono
          value={root}
          onValueChange={(v) => {
            setRoot(v);
            save.reset();
          }}
          error={
            save.isError
              ? errorMessage(save.error)
              : library.missing && !changed
                ? m.settings_root_missing()
                : undefined
          }
          hint={library.freeBytes > 0 ? m.settings_free({ size: formatBytes(library.freeBytes) }) : undefined}
        />
        <Button type="button" variant="outline" size="sm" className="self-start" onClick={() => setPicking(true)}>
          {m.settings_root_pick()}
        </Button>
        <p className="text-muted-foreground">
          {m.settings_root_folders({ folders: library.folders.join(m.list_separator()) })}
        </p>
        {changed && (
          <div className="flex gap-2">
            <Button type="submit" disabled={save.isPending}>
              {save.isPending ? m.common_saving() : m.common_save()}
            </Button>
            <Button
              variant="outline"
              onClick={() => {
                setRoot(library.root);
                save.reset();
              }}
            >
              {m.common_revert()}
            </Button>
          </div>
        )}
      </form>
      <PathPicker
        open={picking}
        onClose={() => setPicking(false)}
        onChoose={(dir) => {
          setRoot(dir);
          save.reset();
          setPicking(false);
        }}
        accept="folder"
        title={m.settings_root_pick_title()}
      />
    </section>
  );
}
