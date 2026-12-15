import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Facts } from '@/components/ui/facts';
import { formatWhen } from '@/lib/format';
import { pageTitle } from '@/components/ui/headings';
import { m } from '@/paraglide/messages';
import { deviceName } from './device';
import { devicesQuery } from './queries';

const shownDevices = 5;

/** The devices signed in to the viewer's account, each with a way to sign it out. */
export function DevicesSection() {
  const { data: devices } = useSuspenseQuery(devicesQuery);
  const [all, setAll] = useState(false);
  const queryClient = useQueryClient();
  const onSettled = () => invalidatePaths(queryClient, '/auth/sessions');
  const end = $api.useMutation('delete', '/auth/sessions/{id}', { onSettled });
  const endOthers = $api.useMutation('delete', '/auth/sessions', { onSettled });
  const others = devices.length - 1;
  const error = end.error ?? endOthers.error;
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-wrap items-end gap-3">
        <div className="flex grow basis-64 flex-col gap-1">
          <h1 className={pageTitle}>{m.account_devices()}</h1>
          <p className="text-subtle-foreground">{m.account_devices_intro()}</p>
        </div>
        {others > 0 && (
          <Button
            variant="outline"
            size="sm"
            disabled={endOthers.isPending}
            onClick={() => {
              end.reset();
              endOthers.mutate({});
            }}
          >
            {m.account_end_others({ count: others })}
          </Button>
        )}
      </div>
      <Card render={<ul />} variant="list">
        {(all ? devices : devices.slice(0, shownDevices)).map((d) => (
          <li key={d.id} className="flex items-center gap-4 px-4 py-3">
            <div className="flex min-w-0 flex-1 flex-col gap-0.5">
              <span className="font-medium">
                {deviceName(d.userAgent)}
                {d.current && (
                  <Badge variant="soft" className="ml-2 text-xs font-normal">
                    {m.account_this_device()}
                  </Badge>
                )}
              </span>
              <span className="text-[13px] text-subtle-foreground">
                <Facts
                  items={[
                    d.ip,
                    m.account_last_used({ date: formatWhen(d.lastSeenAt) }),
                    m.account_signed_in({ date: formatWhen(d.createdAt) }),
                  ]}
                />
              </span>
            </div>
            {!d.current && (
              <Button
                size="sm"
                variant="outline"
                disabled={end.isPending && end.variables.params.path.id === d.id}
                aria-label={m.common_action_for({ action: m.nav_logout(), name: deviceName(d.userAgent) })}
                onClick={() => {
                  endOthers.reset();
                  end.mutate({ params: { path: { id: d.id } } });
                }}
              >
                {m.nav_logout()}
              </Button>
            )}
          </li>
        ))}
        {devices.length > shownDevices && (
          <li>
            <Button variant="ghost" onClick={() => setAll(!all)} className="h-12 w-full rounded-none">
              {all ? m.common_show_less() : m.account_devices_all({ count: devices.length })}
            </Button>
          </li>
        )}
      </Card>
      {error && (
        <p role="alert" className="text-destructive">
          {errorMessage(error)}
        </p>
      )}
    </section>
  );
}
