import { useQuery, useQueryClient } from '@tanstack/react-query';
import { InfoTip } from '@/components/ui/info-tip';
import { $api, errorMessage, type Accent } from '@/api/client';
import { invalidatePaths, statusQuery } from '@/api/queries';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';

const accents: { value: Accent; label: () => string }[] = [
  { value: 'vermilion', label: m.appearance_vermilion },
  { value: 'blue', label: m.appearance_blue },
  { value: 'teal', label: m.appearance_teal },
  { value: 'purple', label: m.appearance_purple },
  { value: 'pink', label: m.appearance_pink },
];

/** The accent everyone sees, picked from swatches drawn in each colour. */
export function AppearanceSection() {
  const { data: status } = useQuery(statusQuery);
  const queryClient = useQueryClient();
  const choose = $api.useMutation('put', '/admin/appearance', {
    onSuccess: () => invalidatePaths(queryClient, '/system/status'),
  });
  const current = choose.isPending ? choose.variables.body.accent : status?.accent;
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className="text-xl font-semibold">{m.appearance_title()}</h2>
        <p className="text-subtle-foreground">
          {m.appearance_intro()}
          <InfoTip>{m.appearance_more()}</InfoTip>
        </p>
      </div>
      <div role="radiogroup" aria-label={m.appearance_accent()} className="flex flex-wrap gap-3">
        {accents.map((a) => {
          const on = a.value === current;
          return (
            <button
              key={a.value}
              type="button"
              role="radio"
              aria-checked={on}
              disabled={choose.isPending}
              onClick={() => choose.mutate({ body: { accent: a.value } })}
              className={cn(
                'flex cursor-pointer flex-col items-center gap-2 rounded-lg border px-4 py-3 outline-none focus-visible:ring-2 focus-visible:ring-primary/50',
                on ? 'border-foreground' : 'border-border hover:bg-accent',
              )}
            >
              {/* The swatch takes its colour from its own data-accent. */}
              <span
                data-accent={a.value}
                className="grid size-8 place-items-center rounded-full bg-primary text-primary-foreground"
              >
                {on && (
                  <svg
                    width="16"
                    height="16"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="3"
                    aria-hidden
                  >
                    <path d="m5 12 5 5 9-10" />
                  </svg>
                )}
              </span>
              <span className={cn('text-[13px]', on ? 'font-semibold text-foreground' : 'text-muted-foreground')}>
                {a.label()}
              </span>
            </button>
          );
        })}
      </div>
      {choose.error && <p className="text-primary">{errorMessage(choose.error)}</p>}
    </section>
  );
}
