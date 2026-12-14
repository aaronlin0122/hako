import { useQueryClient } from '@tanstack/react-query';
import { pageFrame } from '@/components/ui/page';
import { cn } from 'cn';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { $api, type User } from '@/api/client';
import { BackLink } from '@/components/ui/back-link';
import { Button } from '@/components/ui/button';
import { useTitle } from '@/components/ui/use-title';
import { invalidatePaths } from '@/api/queries';
import { formatBytes } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { PathPicker } from '@/features/admin/PathPicker';
import { DropZone } from './FileUploader';
import { guessFields } from './guess';
import { ResourceForm, type ResourceFields } from './ResourceForm';
import { handOff, quotaNote, type Picked } from './upload';

/**
 * Adding a resource, or sending manga for the admin to add to the manga
 * area: its files first, whose names suggest what it is called and what
 * kind it is, then what it is. Its page sends the files. Sent from the
 * browser they are always copied; the admin, at home, can instead browse
 * the server and add its files by link, copy or move on the import page.
 */
export function NewResourcePage({ user, manga, onServer }: { user: User; manga: boolean; onServer: boolean }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const create = $api.useMutation('post', '/resources');
  const admin = user.role === 'admin';
  useTitle(admin ? m.new_resource_admin() : m.new_resource_friend());
  const { data: mine } = $api.useQuery('get', '/resources/mine', {}, { enabled: !admin });
  // undefined: not picked yet; empty: the files come later, on its page.
  const [files, setFiles] = useState<Picked[]>();
  const [browsing, setBrowsing] = useState(false);
  const [typed, setTyped] = useState<Partial<ResourceFields>>({});
  const quota = quotaNote(
    mine,
    (files ?? []).map((f) => ({ name: f.name, size: f.file.size })),
    [],
  );
  const guess = guessFields((files ?? []).map((f) => ({ name: f.name, size: f.file.size })));
  const size = (files ?? []).reduce((n, f) => n + f.file.size, 0);

  return (
    <main id="main" className={cn(pageFrame, 'flex flex-col gap-7 pt-6 pb-24 md:pt-8')}>
      {manga ? (
        <BackLink to="/manga">{m.nav_manga()}</BackLink>
      ) : (
        <BackLink to="/resources">{m.back_to_resources()}</BackLink>
      )}
      <div className="flex flex-col gap-2">
        <h1 className="text-[28px] font-bold">
          {manga ? m.manga_upload() : admin ? m.new_resource_admin() : m.new_resource_friend()}
        </h1>
        <p className="text-muted-foreground">
          {manga ? m.manga_upload_intro() : admin ? m.new_resource_intro() : m.new_resource_intro_friend()}
        </p>
        {quota && (
          <p role="status">
            {quota === 'full' ? m.upload_quota_full() : m.upload_over_quota({ size: formatBytes(quota.room) })}
          </p>
        )}
      </div>
      {files === undefined ? (
        <DropZone
          onPick={(picked) => picked.length > 0 && setFiles(picked)}
          actions={
            onServer && (
              <Button variant="outline" size="sm" onClick={() => setBrowsing(true)}>
                {m.picker_browse()}
              </Button>
            )
          }
        >
          <button
            type="button"
            onClick={() => setFiles([])}
            className="cursor-pointer text-[13px] text-subtle-foreground underline-offset-4 hover:text-foreground hover:underline"
          >
            {m.new_resource_skip_files()}
          </button>
        </DropZone>
      ) : (
        <>
          <div className="flex items-center gap-3 rounded-xl border border-border px-4 py-3">
            <span className="min-w-0 flex-1 text-muted-foreground">
              {files.length > 0
                ? m.new_resource_picked({ count: files.length, size: formatBytes(size) })
                : m.new_resource_no_files()}
            </span>
            <Button variant="ghost" size="sm" onClick={() => setFiles(undefined)}>
              {m.new_resource_repick()}
            </Button>
          </div>
          <ResourceForm
            // Picked again, the names suggest afresh.
            key={files.length > 0 ? files[0]!.name : ''}
            // What was typed outlives picking again; the rest is suggested afresh.
            initial={{ title: guess.title, category: guess.category, description: '', note: '', r18: false, ...typed }}
            onEdit={(patch) => setTyped((t) => ({ ...t, ...patch }))}
            manga={manga}
            withNote={!admin}
            submitLabel={files.length > 0 ? m.new_resource_upload() : m.new_resource_next()}
            pendingLabel={m.common_creating()}
            onSubmit={async (fields) => {
              const r = await create.mutateAsync({ body: { ...fields, manga: manga || undefined } });
              if (files.length > 0) handOff(r.id, files);
              await invalidatePaths(queryClient, '/resources');
              await navigate({ to: '/resources/$id', params: { id: r.id } });
            }}
          />
        </>
      )}
      <p className="-mt-4 text-[13px] text-subtle-foreground">
        {onServer ? m.new_resource_copies_or_browse() : m.new_resource_copies()}
      </p>
      {onServer && (
        <PathPicker
          open={browsing}
          onClose={() => setBrowsing(false)}
          onChoose={(source) =>
            void navigate(
              manga
                ? { to: '/admin/manga/import', search: { source } }
                : { to: '/admin/resources', search: { source } },
            )
          }
          accept={manga ? 'manga' : 'any'}
          title={manga ? m.manga_import_source_title() : m.resource_import_pick_title()}
        />
      )}
    </main>
  );
}
