import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage } from '@/api/client';
import { statusQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { formatBytes } from '@/lib/format';
import { NetworkSection } from './NetworkSection';
import { SecuritySection } from './SecuritySection';
import { m } from '@/paraglide/messages';

export function SettingsPage() {
  const { data: status } = useSuspenseQuery(statusQuery);
  return (
    <div className="flex max-w-[720px] flex-col gap-10">
      <LibrarySection />
      <NetworkSection />
      <SecuritySection />
      <section className="flex flex-col gap-2">
        <h2 className="text-xl font-semibold">{m.settings_system()}</h2>
        <dl className="grid grid-cols-[120px_1fr] gap-y-2 text-fg-muted">
          <dt>{m.settings_version()}</dt>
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
        <h2 className="text-xl font-semibold">{m.settings_library()}</h2>
        <p className="text-fg-subtle">{m.settings_library_intro()}</p>
      </div>
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate({ body: { root: root.trim() } });
        }}
      >
        <Field
          label={m.settings_root()}
          mono
          value={root}
          onValueChange={setRoot}
          error={save.isError ? errorMessage(save.error) : undefined}
          hint={library.freeBytes > 0 ? m.settings_free({ size: formatBytes(library.freeBytes) }) : undefined}
        />
        <dl className="grid grid-cols-[120px_1fr] gap-y-2 text-fg-muted">
          <dt>{m.nav_anime()}</dt>
          <dd className="font-mono text-[13px] text-fg">{library.animeDir}</dd>
          <dt>{m.nav_resources()}</dt>
          <dd className="font-mono text-[13px] text-fg">{library.filesDir}</dd>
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
