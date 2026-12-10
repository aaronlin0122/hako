import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage } from '@/api/client';
import { statusQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { formatBytes } from '@/lib/format';
import { NetworkSection } from './NetworkSection';
import { SecuritySection } from './SecuritySection';

export function SettingsPage() {
  const { data: status } = useSuspenseQuery(statusQuery);
  return (
    <div className="flex max-w-[720px] flex-col gap-10">
      <LibrarySection />
      <NetworkSection />
      <SecuritySection />
      <section className="flex flex-col gap-2">
        <h2 className="text-xl font-semibold">系統</h2>
        <dl className="grid grid-cols-[120px_1fr] gap-y-2 text-fg-muted">
          <dt>版本</dt>
          <dd className="font-mono text-[13px] text-fg">{status.version}</dd>
        </dl>
      </section>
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
        <h2 className="text-xl font-semibold">媒體庫</h2>
        <p className="text-fg-subtle">改位置不會搬動已經在舊位置的檔案。</p>
      </div>
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate({ body: { root: root.trim() } });
        }}
      >
        <Field
          label="根目錄"
          mono
          value={root}
          onValueChange={setRoot}
          error={save.isError ? errorMessage(save.error) : undefined}
          hint={library.freeBytes > 0 ? `這顆硬碟還有 ${formatBytes(library.freeBytes)}` : undefined}
        />
        <dl className="grid grid-cols-[120px_1fr] gap-y-2 text-fg-muted">
          <dt>動漫</dt>
          <dd className="font-mono text-[13px] text-fg">{library.animeDir}</dd>
          <dt>資源</dt>
          <dd className="font-mono text-[13px] text-fg">{library.filesDir}</dd>
        </dl>
        {changed && (
          <div className="flex gap-2">
            <Button type="submit" disabled={save.isPending}>
              {save.isPending ? '儲存中…' : '儲存'}
            </Button>
            <Button variant="outline" onClick={() => setRoot(library.root)}>
              還原
            </Button>
          </div>
        )}
      </form>
    </section>
  );
}
