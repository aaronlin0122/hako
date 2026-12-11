import { Card } from '@/components/ui/card';
import { cn } from '@/lib/cn';
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useLocation } from '@tanstack/react-router';
import { type ReactNode, useEffect, useState } from 'react';
import { $api, errorMessage, failureMessage } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Progress } from '@/components/ui/progress';
import { TextField } from '@/components/ui/text-field';
import { formatBytes, formatWhen } from '@/lib/format';
import { AppearanceSection } from './AppearanceSection';
import { BackupStatus } from './BackupStatus';
import { NetworkSection } from './NetworkSection';
import { SecuritySection } from './SecuritySection';
import { SharesSection } from './SharesSection';
import { TmdbSection } from './TmdbSection';
import { UpdateStatus, UpdateToken } from './UpdateStatus';
import { m } from '@/paraglide/messages';

const panel = 'p-5 shadow-card md:p-6';

const sections = [
  { id: 'library', label: m.settings_library },
  { id: 'tmdb', label: m.tmdb_title },
  { id: 'network', label: m.network_title },
  { id: 'security', label: m.security_title },
  { id: 'shares', label: m.settings_shares_title },
  { id: 'appearance', label: m.appearance_title },
  { id: 'system', label: m.settings_system },
];

export function SettingsPage() {
  // A link to one section, such as from 總覽, lands on it once it is drawn.
  const hash = useLocation({ select: (l) => l.hash });
  useEffect(() => {
    if (hash) document.getElementById(hash)?.scrollIntoView();
  }, [hash]);
  return (
    <div className="flex gap-12">
      <h1 className="sr-only">{m.admin_tab_settings()}</h1>
      <nav aria-label={m.settings_sections()} className="sticky top-24 hidden w-36 shrink-0 self-start xl:block">
        <ul className="flex flex-col gap-1">
          {sections.map((s) => (
            <li key={s.id}>
              <a
                href={`#${s.id}`}
                className="block rounded-full px-3 py-1.5 text-muted-foreground hover:bg-accent hover:text-foreground"
              >
                {s.label()}
              </a>
            </li>
          ))}
        </ul>
      </nav>
      <div className="flex max-w-[760px] min-w-0 flex-1 flex-col gap-5 [&>*]:scroll-mt-24">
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
        <Card id="shares" className={panel}>
          <SharesSection />
        </Card>
        <Card id="appearance" className={panel}>
          <AppearanceSection />
        </Card>
        <Card render={<section />} id="system" className={cn(panel, 'flex flex-col gap-2')}>
          <h2 className="text-xl font-semibold">{m.settings_system()}</h2>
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
          </dl>
        </Card>
      </div>
    </div>
  );
}

// While a download is under way or about to start, look again every second.
const ffmpegQuery = $api.queryOptions('get', '/admin/ffmpeg', undefined, {
  refetchInterval: (q) => {
    const f = q.state.data;
    return f?.managed && (f.state === 'downloading' || f.state === 'missing') ? 1000 : false;
  },
});

/** The ffmpeg version, a download under way, and a newer build to install. */
function FFmpegStatus() {
  const { data: ffmpeg } = useSuspenseQuery(ffmpegQuery);
  const queryClient = useQueryClient();
  const update = $api.useMutation('post', '/admin/ffmpeg/update', {
    onSuccess: (data) => queryClient.setQueryData(ffmpegQuery.queryKey, data),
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
      {ffmpeg.error && ffmpeg.state === 'failed' && <p className="text-primary">{failureMessage(ffmpeg.error)}</p>}
      {update.isError && <p className="text-primary">{errorMessage(update.error)}</p>}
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
  const queryClient = useQueryClient();
  const save = $api.useMutation('put', '/admin/library', {
    onSuccess: (data) => {
      queryClient.setQueryData(libraryQuery.queryKey, data);
      setRoot(data.root);
    },
  });
  const changed = root.trim() !== library.root;

  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className="text-xl font-semibold">{m.settings_library()}</h2>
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
          onValueChange={setRoot}
          error={save.isError ? errorMessage(save.error) : undefined}
          hint={library.freeBytes > 0 ? m.settings_free({ size: formatBytes(library.freeBytes) }) : undefined}
        />
        <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-6 gap-y-2 text-muted-foreground md:grid-cols-[120px_minmax(0,1fr)] md:gap-x-0">
          <dt>{m.nav_anime()}</dt>
          <dd className="font-mono text-[13px] break-all text-foreground">{library.animeDir}</dd>
          <dt>{m.nav_resources()}</dt>
          <dd className="font-mono text-[13px] break-all text-foreground">{library.filesDir}</dd>
        </dl>
        {changed && (
          <div className="flex gap-2">
            <Button type="submit" disabled={save.isPending}>
              {save.isPending ? m.common_saving() : m.common_save()}
            </Button>
            <Button variant="outline" onClick={() => setRoot(library.root)}>
              {m.common_revert()}
            </Button>
          </div>
        )}
      </form>
    </section>
  );
}
