import { useQueryClient } from '@tanstack/react-query';
import { $api, errorMessage, type ResourceDetail } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Input } from '@/components/ui/input';
import { Pills } from '@/components/ui/pills';
import { CopyLink, sharePaths } from '@/features/shares/ShareTable';
import { useLinkBase } from '@/features/shell/links';
import { m } from '@/paraglide/messages';

/**
 * Whether a published resource is public, for the admin to change: public,
 * it has one lasting link anyone with the address opens, shown to copy.
 */
export function PublicPanel({ r }: { r: ResourceDetail }) {
  const queryClient = useQueryClient();
  const set = $api.useMutation('put', '/resources/{id}/public', {
    onSuccess: () => invalidatePaths(queryClient, ...sharePaths),
  });
  const { base, homeOnly } = useLinkBase();
  const link = r.publicToken ? `${base}/s/${r.publicToken}` : '';
  return (
    <section className="flex flex-col gap-3 rounded-2xl border border-border-soft p-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="font-semibold">{m.resource_visibility()}</h2>
        {!(r.r18 && !r.public) && (
          <Pills
            label={m.resource_visibility()}
            options={[
              { value: 'private', label: m.resource_private() },
              { value: 'public', label: m.resource_public() },
            ]}
            value={r.public ? 'public' : 'private'}
            onChange={(v) =>
              !set.isPending && set.mutate({ params: { path: { id: r.id } }, body: { public: v === 'public' } })
            }
          />
        )}
      </div>
      <p className="text-[13px] text-subtle-foreground">
        {r.public ? m.resource_public_hint() : r.r18 ? m.resource_public_r18() : m.resource_private_hint()}
      </p>
      {link && (
        <div className="flex gap-2">
          <Input
            readOnly
            value={link}
            aria-label={m.resource_public_link()}
            onFocus={(e) => e.target.select()}
            className="h-8 bg-muted font-mono md:text-[13px]"
          />
          <CopyLink token={r.publicToken!} />
        </div>
      )}
      {link && homeOnly && <p className="text-[13px] text-subtle-foreground">{m.links_home_only()}</p>}
      {set.isError && (
        <p role="alert" className="text-destructive">
          {errorMessage(set.error)}
        </p>
      )}
    </section>
  );
}
