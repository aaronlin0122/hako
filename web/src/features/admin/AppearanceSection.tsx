import { useQuery, useQueryClient } from '@tanstack/react-query';
import { InfoTip } from '@/components/ui/info-tip';
import { Label } from '@/components/ui/label';
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group';
import { Check } from 'lucide-react';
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
      <RadioGroup
        aria-label={m.appearance_accent()}
        value={current}
        disabled={choose.isPending}
        onValueChange={(accent) => choose.mutate({ body: { accent } })}
        className="flex flex-wrap gap-3"
      >
        {accents.map((a) => (
          <Label
            key={a.value}
            className="flex cursor-pointer flex-col items-center gap-2 rounded-lg border border-border px-4 py-3 font-normal hover:bg-accent has-focus-visible:ring-3 has-focus-visible:ring-ring/50 has-data-checked:border-foreground has-data-checked:hover:bg-transparent"
          >
            <RadioGroupItem value={a.value} className="sr-only" />
            {/* The swatch takes its colour from its own data-accent. */}
            <span
              data-accent={a.value}
              className="grid size-8 place-items-center rounded-full bg-primary text-primary-foreground"
            >
              {a.value === current && <Check size={16} strokeWidth={3} />}
            </span>
            <span
              className={cn(
                'text-[13px]',
                a.value === current ? 'font-semibold text-foreground' : 'text-muted-foreground',
              )}
            >
              {a.label()}
            </span>
          </Label>
        ))}
      </RadioGroup>
      {choose.error && <p className="text-primary">{errorMessage(choose.error)}</p>}
    </section>
  );
}
