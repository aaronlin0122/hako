import { useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { $api, type User } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { ResourceForm } from './ResourceForm';

/** Step 1 of adding a resource: what it is. Files come next, on its page. */
export function NewResourcePage({ user }: { user: User }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const create = $api.useMutation('post', '/resources');
  const admin = user.role === 'admin';
  return (
    <main className="mx-auto flex max-w-[640px] flex-col gap-7 px-6 pt-4 pb-24">
      <div className="flex flex-col gap-2">
        <h1 className="text-[28px] font-bold">{admin ? '新增資源' : '上傳'}</h1>
        <p className="text-fg-muted">
          {admin ? '先填基本資料，下一步再放檔案。' : '先填基本資料，下一步再放檔案。送出後要等管理員核准才會公開。'}
        </p>
      </div>
      <ResourceForm
        initial={{ title: '', category: 'software', description: '', note: '' }}
        withNote={!admin}
        submitLabel="下一步：放檔案"
        pendingLabel="建立中…"
        onSubmit={async (fields) => {
          const r = await create.mutateAsync({ body: fields });
          await invalidatePaths(queryClient, '/resources');
          await navigate({ to: '/resources/$id', params: { id: r.id } });
        }}
      />
    </main>
  );
}
