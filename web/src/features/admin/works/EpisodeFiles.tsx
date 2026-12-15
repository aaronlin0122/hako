import { useQueryClient } from '@tanstack/react-query';
import { $api, errorMessage, type AdminEpisodeFile, type AdminWork } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { formatBytes, formatEpisode } from '@/lib/format';
import { useArmed } from '@/lib/use-armed';
import { m } from '@/paraglide/messages';

/** The work's episode files, each of which can be deleted on its own. */
export function EpisodeFiles({ work: w }: { work: AdminWork }) {
  const { data } = $api.useQuery('get', '/admin/anime/works/{id}/episodes', { params: { path: { id: w.id } } });
  if (!data || data.length === 0) return null;
  return (
    <section className="flex flex-col gap-1.5">
      <h3 className="font-medium">{m.works_files_title()}</h3>
      <p className="text-[13px] text-subtle-foreground">{m.works_files_summary({ count: data.length })}</p>
      <Collapsible className="text-[13px] text-subtle-foreground">
        <CollapsibleTrigger>{m.works_files_list()}</CollapsibleTrigger>
        <CollapsibleContent>
          <ul className="mt-1.5 flex max-h-72 flex-col overflow-y-auto">
            {data.map((e) => (
              <FileRow key={e.id} episode={e} />
            ))}
          </ul>
        </CollapsibleContent>
      </Collapsible>
    </section>
  );
}

function FileRow({ episode: e }: { episode: AdminEpisodeFile }) {
  const queryClient = useQueryClient();
  // The file goes to the trash: the first tap asks.
  const [confirming, setConfirming] = useArmed<true>();
  const remove = $api.useMutation('delete', '/admin/anime/episodes/{id}/file', {
    onSuccess: () => invalidatePaths(queryClient, '/admin/anime', '/anime', '/admin/jobs'),
  });
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-0.5 border-b border-border-soft py-1.5 last:border-b-0">
      <span className="w-16 shrink-0 font-medium text-foreground">{formatEpisode(e.number)}</span>
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="wrap-anywhere" title={e.path}>
          {e.path.split('/').pop()}
        </span>
        <span className="tabular-nums">{formatBytes(e.sizeBytes)}</span>
      </span>
      <Button
        size="sm"
        variant={confirming ? 'destructive' : 'ghost'}
        disabled={remove.isPending}
        onClick={() => (confirming ? remove.mutate({ params: { path: { id: e.id } } }) : setConfirming(true))}
        onBlur={() => setConfirming(undefined)}
      >
        {confirming ? m.works_file_remove_confirm() : m.works_file_remove()}
      </Button>
      {remove.error && <p className="w-full text-destructive">{errorMessage(remove.error)}</p>}
    </li>
  );
}
