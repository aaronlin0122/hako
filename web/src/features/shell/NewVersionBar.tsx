import { useQuery } from '@tanstack/react-query';
import { pageFrame } from '@/components/ui/page';
import { cn } from 'cn';
import { RefreshCw } from 'lucide-react';
import { pageVersion, statusQuery } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { m } from '@/paraglide/messages';

/** How often an open page asks which version of hako is running. */
const versionCheck = 60_000;

/**
 * hako was updated while this page stayed open. The page still runs the old
 * version's code, and the next page it has not loaded yet is gone from the
 * server, so it offers to load the new one when it suits the person.
 */
export function NewVersionBar() {
  const { data } = useQuery({ ...statusQuery, refetchInterval: versionCheck });
  if (!data || data.version === pageVersion(data.version)) return null;
  return (
    <div role="status" className="border-b border-border-soft bg-muted">
      <div className={cn(pageFrame, 'flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-2.5')}>
        <span>{m.new_version_ready({ version: data.version })}</span>
        <Button size="sm" onClick={() => window.location.reload()}>
          <RefreshCw />
          {m.new_version_reload()}
        </Button>
      </div>
    </div>
  );
}
