import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { InfoTip } from '@/components/ui/info-tip';
import { useState } from 'react';
import { $api, errorMessage } from '@/api/client';
import { Button } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { useArmed } from '@/lib/use-armed';
import { m } from '@/paraglide/messages';
import { tmdbQuery } from './settingsQueries';
import { sectionTitle } from '@/components/ui/headings';

/** The TMDB key that gives works their Traditional Chinese text. */
export function TmdbSection() {
  const { data: tmdb } = useSuspenseQuery(tmdbQuery);
  const [key, setKey] = useState('');
  // A removed key has to be found and typed again: the first tap asks.
  const [confirming, setConfirming] = useArmed<true>();
  const queryClient = useQueryClient();
  const save = $api.useMutation('put', '/admin/tmdb', {
    onSuccess: (data) => {
      queryClient.setQueryData(tmdbQuery.queryKey, data);
      setKey('');
    },
  });

  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className={sectionTitle}>{m.tmdb_title()}</h2>
        <p className="text-subtle-foreground">
          {m.tmdb_intro()}
          <InfoTip>{m.tmdb_more()}</InfoTip>
        </p>
        <a
          href="https://www.themoviedb.org/settings/api"
          target="_blank"
          rel="noreferrer"
          className="self-start text-foreground underline underline-offset-4"
        >
          {m.tmdb_get_key()}
        </a>
      </div>
      {tmdb.configured ? (
        <div className="flex items-center gap-3">
          <span className="text-foreground">{m.tmdb_configured()}</span>
          <Button
            variant="outline"
            size="sm"
            disabled={save.isPending}
            onClick={() => (confirming ? save.mutate({ body: { key: '' } }) : setConfirming(true))}
            onBlur={() => setConfirming(undefined)}
          >
            {confirming ? m.common_confirm_remove() : m.tmdb_remove()}
          </Button>
          {save.isError && (
            <span role="alert" className="text-[13px] text-destructive">
              {errorMessage(save.error)}
            </span>
          )}
        </div>
      ) : (
        <form
          className="flex items-start gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate({ body: { key: key.trim() } });
          }}
        >
          <TextField
            label={m.tmdb_key()}
            type="password"
            autoComplete="off"
            mono
            className="flex-1"
            value={key}
            onValueChange={setKey}
            hint={m.tmdb_key_hint()}
            error={save.isError ? errorMessage(save.error) : undefined}
          />
          <Button type="submit" className="mt-[27px] h-11" disabled={!key.trim() || save.isPending}>
            {save.isPending ? m.tmdb_checking() : m.common_save()}
          </Button>
        </form>
      )}
    </section>
  );
}
