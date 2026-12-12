import { useId, useState } from 'react';
import { errorMessage, type Category } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Field, FieldLabel } from '@/components/ui/field';
import { Textarea } from '@/components/ui/textarea';
import { TextField } from '@/components/ui/text-field';
import { Pills } from '@/components/ui/pills';
import { categories } from './categories';
import { m } from '@/paraglide/messages';

export type ResourceFields = { title: string; category: Category; description: string; note: string };

type ResourceFormProps = {
  initial: ResourceFields;
  /** Friends write a note to the admin; the admin does not. */
  withNote: boolean;
  submitLabel: string;
  pendingLabel: string;
  onSubmit: (fields: ResourceFields) => Promise<unknown>;
  onCancel?: () => void;
};

/** Name, category, description and the note to the admin. */
export function ResourceForm({ initial, withNote, submitLabel, pendingLabel, onSubmit, onCancel }: ResourceFormProps) {
  const [fields, setFields] = useState(initial);
  const [error, setError] = useState<string>();
  const [pending, setPending] = useState(false);
  const descId = useId();
  const set = (patch: Partial<ResourceFields>) => setFields((f) => ({ ...f, ...patch }));

  return (
    <form
      noValidate
      className="flex flex-col gap-5"
      onSubmit={(e) => {
        e.preventDefault();
        if (!fields.title.trim()) {
          setError(m.resource_title_required());
          return;
        }
        setError(undefined);
        setPending(true);
        onSubmit({ ...fields, title: fields.title.trim() })
          .catch((err: unknown) => setError(errorMessage(err)))
          .finally(() => setPending(false));
      }}
    >
      <TextField
        label={m.resource_title()}
        maxLength={100}
        value={fields.title}
        onValueChange={(title) => set({ title })}
        autoFocus
      />
      <div className="flex flex-col gap-2">
        <span className="font-medium">{m.resource_category()}</span>
        <Pills
          label={m.resource_category()}
          options={categories}
          value={fields.category}
          onChange={(category) => set({ category })}
        />
      </div>
      <Field>
        <FieldLabel htmlFor={descId}>{m.resource_description()}</FieldLabel>
        <Textarea
          id={descId}
          rows={5}
          maxLength={5000}
          value={fields.description}
          onChange={(e) => set({ description: e.target.value })}
          className="field-sizing-fixed"
        />
      </Field>
      {withNote && (
        <TextField
          label={m.resource_note()}
          hint={m.resource_note_hint()}
          maxLength={200}
          value={fields.note}
          onValueChange={(note) => set({ note })}
        />
      )}
      {error && (
        <p role="alert" className="text-destructive">
          {error}
        </p>
      )}
      <div className="flex justify-end gap-2">
        {onCancel && (
          <Button variant="outline" onClick={onCancel}>
            {m.common_cancel()}
          </Button>
        )}
        <Button type="submit" disabled={pending}>
          {pending ? pendingLabel : submitLabel}
        </Button>
      </div>
    </form>
  );
}
