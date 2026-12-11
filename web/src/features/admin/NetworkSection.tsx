import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { $api, errorMessage, failureMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import type { components } from '@/api/schema.gen';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { cn } from '@/lib/cn';
import { daysUntil, formatDate, formatWhen } from '@/lib/format';
import { m } from '@/paraglide/messages';

// While a certificate is being requested, look again every few seconds.
export const networkQuery = $api.queryOptions('get', '/admin/network', undefined, {
  refetchInterval: (q) => {
    const n = q.state.data;
    return n?.host && !n.certExpires && !n.lastError && !n.listenError ? 3000 : false;
  },
});

/** The public address friends use, its certificate and a connection test. */
export function NetworkSection() {
  const { data: network } = useSuspenseQuery(networkQuery);
  const [host, setHost] = useState(network.host);
  const queryClient = useQueryClient();
  const save = $api.useMutation('put', '/admin/network', {
    onSuccess: (data) => {
      queryClient.setQueryData(networkQuery.queryKey, data);
      setHost(data.host);
      test.reset();
      void invalidatePaths(queryClient, '/system/status');
    },
  });
  const test = $api.useMutation('post', '/admin/network/test');
  const changed = host.trim().toLowerCase() !== network.host;

  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className="text-xl font-semibold">{m.network_title()}</h2>
        <p className="text-fg-subtle">{m.network_intro()}</p>
      </div>
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate({ body: { host: host.trim() } });
        }}
      >
        <Field
          label={m.network_host()}
          mono
          placeholder={m.network_host_placeholder()}
          value={host}
          onValueChange={setHost}
          error={save.isError ? errorMessage(save.error) : undefined}
          hint={m.network_host_hint()}
        />
        {changed && (
          <div className="flex gap-2">
            <Button type="submit" disabled={save.isPending}>
              {save.isPending
                ? m.common_saving()
                : network.host && !host.trim()
                  ? m.network_turn_off()
                  : m.common_save()}
            </Button>
            <Button variant="outline" onClick={() => setHost(network.host)}>
              {m.common_revert()}
            </Button>
          </div>
        )}
      </form>

      <dl className="grid grid-cols-[120px_1fr] gap-y-2 text-fg-muted">
        <dt>{m.network_port()}</dt>
        <dd className={cn(network.listenError ? 'text-accent' : 'text-fg')}>
          {network.listenError ? failureMessage(network.listenError) : m.network_port_open()}
        </dd>
        <dt>{m.network_cert()}</dt>
        <dd className="text-fg">
          <CertStatus network={network} />
        </dd>
        <dt>{m.network_admin()}</dt>
        <dd className="text-fg">{m.network_admin_rule()}</dd>
      </dl>

      {network.host && (
        <div className="flex flex-col gap-3">
          <Button variant="outline" className="self-start" disabled={test.isPending} onClick={() => test.mutate({})}>
            {test.isPending ? m.network_testing() : m.network_test()}
          </Button>
          {test.isError && (
            <p role="alert" className="text-accent">
              {errorMessage(test.error)}
            </p>
          )}
          {test.data && (
            <ul className="flex flex-col gap-1.5 rounded-lg bg-surface px-4 py-3 text-fg-muted">
              <li>
                {test.data.resolveError
                  ? m.network_not_found({ host: network.host, error: test.data.resolveError })
                  : m.network_points_to({
                      host: network.host,
                      addresses: test.data.addresses.join(m.list_separator()),
                    })}
              </li>
              {!test.data.resolveError && (
                <li className={test.data.reached ? 'text-ok' : 'text-accent'}>
                  {test.data.reached ? m.network_reached() : m.network_unreachable({ error: test.data.connectError })}
                </li>
              )}
              {!test.data.reached && !test.data.resolveError && (
                <li className="text-[13px] text-fg-subtle">{m.network_hairpin()}</li>
              )}
            </ul>
          )}
        </div>
      )}
    </section>
  );
}

type Network = components['schemas']['Network'];

function CertStatus({ network }: { network: Network }) {
  if (!network.host) return <span className="text-fg-muted">{m.network_no_host()}</span>;
  if (network.certExpires) {
    return (
      <span>
        {m.network_cert_valid({ date: formatDate(network.certExpires), days: daysUntil(network.certExpires) })}
        {network.certIssuer && <span className="text-fg-subtle"> · {network.certIssuer}</span>}
      </span>
    );
  }
  if (network.lastError) {
    return (
      <span className="text-accent">
        {m.network_cert_failed({
          when: network.lastErrorAt ? formatWhen(network.lastErrorAt) : '',
          error: network.lastError,
        })}
      </span>
    );
  }
  if (network.listenError) return <span className="text-fg-muted">{m.network_cert_no_port()}</span>;
  return <span className="text-fg-muted">{m.network_cert_pending()}</span>;
}
