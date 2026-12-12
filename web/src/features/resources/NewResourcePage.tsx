import { useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { $api, type User } from '@/api/client';
import { BackLink } from '@/components/ui/back-link';
import { invalidatePaths } from '@/api/queries';
import { ResourceForm } from './ResourceForm';
import { m } from '@/paraglide/messages';

/**
 * Step 1 of adding a resource, or of sending manga for the admin to add to
 * the manga area: what it is. Files come next, on its page.
 */
export function NewResourcePage({ user, manga }: { user: User; manga: boolean }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const create = $api.useMutation('post', '/resources');
  const admin = user.role === 'admin';
  // Files go in only after this step: say first when there is no room left.
  const { data: mine } = $api.useQuery('get', '/resources/mine', {}, { enabled: !admin });
  const full = mine !== undefined && mine.quotaBytes > 0 && mine.usedBytes >= mine.quotaBytes;
  return (
    <main id="main" className="mx-auto flex max-w-[640px] flex-col gap-7 px-5 pt-6 pb-24 md:pt-8">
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
        {full && <p role="status">{m.upload_quota_full()}</p>}
      </div>
      <ResourceForm
        initial={{ title: '', category: 'software', description: '', note: '', r18: false }}
        manga={manga}
        withNote={!admin}
        submitLabel={m.new_resource_next()}
        pendingLabel={m.common_creating()}
        onSubmit={async (fields) => {
          const r = await create.mutateAsync({ body: { ...fields, manga: manga || undefined } });
          await invalidatePaths(queryClient, '/resources');
          await navigate({ to: '/resources/$id', params: { id: r.id } });
        }}
      />
    </main>
  );
}
