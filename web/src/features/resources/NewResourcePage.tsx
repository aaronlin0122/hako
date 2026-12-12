import { useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { $api, type User } from '@/api/client';
import { BackLink } from '@/components/ui/back-link';
import { invalidatePaths } from '@/api/queries';
import { ResourceForm } from './ResourceForm';
import { m } from '@/paraglide/messages';

/** Step 1 of adding a resource: what it is. Files come next, on its page. */
export function NewResourcePage({ user }: { user: User }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const create = $api.useMutation('post', '/resources');
  const admin = user.role === 'admin';
  return (
    <main id="main" className="mx-auto flex max-w-[640px] flex-col gap-7 px-5 pt-6 pb-24 md:pt-8">
      <BackLink to="/resources">{m.back_to_resources()}</BackLink>
      <div className="flex flex-col gap-2">
        <h1 className="text-[28px] font-bold">{admin ? m.new_resource_admin() : m.new_resource_friend()}</h1>
        <p className="text-muted-foreground">{admin ? m.new_resource_intro() : m.new_resource_intro_friend()}</p>
      </div>
      <ResourceForm
        initial={{ title: '', category: 'software', description: '', note: '' }}
        withNote={!admin}
        submitLabel={m.new_resource_next()}
        pendingLabel={m.common_creating()}
        onSubmit={async (fields) => {
          const r = await create.mutateAsync({ body: fields });
          await invalidatePaths(queryClient, '/resources');
          await navigate({ to: '/resources/$id', params: { id: r.id } });
        }}
      />
    </main>
  );
}
