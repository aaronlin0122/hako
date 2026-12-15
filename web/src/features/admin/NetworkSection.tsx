import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { InfoTip } from '@/components/ui/info-tip';
import { useState } from 'react';
import { $api, errorMessage, failureMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import type { components } from '@/api/schema.gen';
import { Button } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { cn } from 'cn';
import { daysUntil, formatDate, formatWhen } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { networkQuery } from './settingsQueries';
import { sectionTitle } from '@/components/ui/headings';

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
      void invalidatePaths(queryClient, '/system/status', '/admin/attention');
    },
  });
  const test = $api.useMutation('post', '/admin/network/test');
  const changed = host.trim().toLowerCase() !== network.host;

  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className={sectionTitle}>{m.network_title()}</h2>
        <p className="text-subtle-foreground">
          {m.network_intro()}
          <InfoTip>{m.network_more()}</InfoTip>
        </p>
      </div>
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate({ body: { host: host.trim() } });
        }}
      >
        <TextField
          label={m.network_host()}
          mono
          placeholder={m.network_host_placeholder()}
          value={host}
          onValueChange={(v) => {
            setHost(v);
            save.reset();
          }}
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
            <Button
              variant="outline"
              onClick={() => {
                setHost(network.host);
                save.reset();
              }}
            >
              {m.common_revert()}
            </Button>
          </div>
        )}
      </form>

      <dl className="grid grid-cols-[120px_1fr] gap-y-2 text-muted-foreground">
        <dt>{m.network_port()}</dt>
        <dd className={cn(network.listenError ? 'text-destructive' : 'text-foreground')}>
          {network.listenError ? failureMessage(network.listenError) : m.network_port_open()}
        </dd>
        <dt>{m.network_cert()}</dt>
        <dd className="text-foreground">
          <CertStatus network={network} />
        </dd>
        <dt>{m.network_admin()}</dt>
        <dd className="text-foreground">{m.network_admin_rule()}</dd>
      </dl>

      {network.host && (
        <div className="flex flex-col gap-3">
          <Button variant="outline" className="self-start" disabled={test.isPending} onClick={() => test.mutate({})}>
            {test.isPending ? m.network_testing() : m.network_test()}
          </Button>
          {test.isError && (
            <p role="alert" className="text-destructive">
              {errorMessage(test.error)}
            </p>
          )}
          {test.data && (
            <ul className="flex flex-col gap-1.5 rounded-lg bg-muted px-4 py-3 text-muted-foreground">
              <li>
                {test.data.resolveError
                  ? m.network_not_found({ host: network.host, reason: resolveReason[test.data.resolveError]() })
                  : m.network_points_to({
                      host: network.host,
                      addresses: test.data.addresses.join(m.list_separator()),
                    })}
              </li>
              {!test.data.resolveError && (
                <li className={test.data.reached ? 'text-success' : 'text-destructive'}>
                  {test.data.reached
                    ? m.network_reached()
                    : m.network_unreachable({ reason: connectReason[test.data.connectError ?? 'failed']() })}
                </li>
              )}
              {!test.data.reached && !test.data.resolveError && (
                <li className="text-[13px] text-subtle-foreground">{m.network_hairpin()}</li>
              )}
            </ul>
          )}
        </div>
      )}
    </section>
  );
}

type Network = components['schemas']['Network'];
type Check = components['schemas']['NetworkCheck'];

const resolveReason: Record<NonNullable<Check['resolveError']>, () => string> = {
  not_found: m.network_resolve_not_found,
  timeout: m.network_resolve_timeout,
  failed: m.network_resolve_failed,
};

const connectReason: Record<NonNullable<Check['connectError']>, () => string> = {
  refused: m.network_connect_refused,
  timeout: m.network_connect_timeout,
  certificate: m.network_connect_certificate,
  failed: m.network_connect_failed,
};

const certReason: Record<NonNullable<Network['lastError']>, () => string> = {
  rate_limited: m.network_cert_rate_limited,
  unreachable: m.network_cert_unreachable,
  timeout: m.network_cert_timeout,
  failed: m.network_cert_problem_failed,
};

function CertStatus({ network }: { network: Network }) {
  if (!network.host) return <span className="text-muted-foreground">{m.network_no_host()}</span>;
  if (network.certExpires && network.certOverdue) {
    const date = formatDate(network.certExpires);
    const days = daysUntil(network.certExpires);
    return (
      <span className="text-destructive">
        {days > 0 ? m.network_cert_overdue({ date, days }) : m.network_cert_expired({ date })}
      </span>
    );
  }
  if (network.certExpires) {
    return (
      <span>
        {m.network_cert_valid({ date: formatDate(network.certExpires), days: daysUntil(network.certExpires) })}
        {network.certIssuer && (
          <span className="text-subtle-foreground">
            {m.common_title_separator()}
            {network.certIssuer}
          </span>
        )}
      </span>
    );
  }
  if (network.lastError) {
    return (
      <span className="text-destructive">
        {m.network_cert_failed({
          when: network.lastErrorAt ? formatWhen(network.lastErrorAt) : '',
          reason: certReason[network.lastError](),
        })}
      </span>
    );
  }
  if (network.listenError) return <span className="text-muted-foreground">{m.network_cert_no_port()}</span>;
  return <span className="text-muted-foreground">{m.network_cert_pending()}</span>;
}
