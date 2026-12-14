import { useId, useState } from 'react';
import { errorMessage, type Category } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Label } from '@/components/ui/label';
import { Field, FieldLabel } from '@/components/ui/field';
import { Textarea } from '@/components/ui/textarea';
import { TextField } from '@/components/ui/text-field';
import { Pills } from '@/components/ui/pills';
import { categories } from './categories';
import { m } from '@/paraglide/messages';

export type ResourceFields = { title: string; category: Category; description: string; note: string; r18: boolean };

type ResourceFormProps = {
  initial: ResourceFields;
  /** A manga upload: only its title, R18 and the note; the admin finds the rest on Bangumi. */
  manga?: boolean;
  /** Friends write a note to the admin; the admin does not. */
  withNote: boolean;
  submitLabel: string;
  pendingLabel: string;
  onSubmit: (fields: ResourceFields) => Promise<unknown>;
  onCancel?: () => void;
  /** Each change the viewer makes, for a page that outlives the form. */
  onEdit?: (patch: Partial<ResourceFields>) => void;
};

/** Name, category, description, whether it is R18, and the note to the admin. */
export function ResourceForm({
  initial,
  manga = false,
  withNote,
  submitLabel,
  pendingLabel,
  onSubmit,
  onCancel,
  onEdit,
}: ResourceFormProps) {
  const [fields, setFields] = useState(initial);
  const [error, setError] = useState<string>();
  const [pending, setPending] = useState(false);
  const descId = useId();
  const set = (patch: Partial<ResourceFields>) => {
    setFields((f) => ({ ...f, ...patch }));
    onEdit?.(patch);
  };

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
        label={manga ? m.manga_upload_title() : m.resource_title()}
        maxLength={100}
        value={fields.title}
        onValueChange={(title) => set({ title })}
        autoFocus
      />
      {!manga && (
        <div className="flex flex-col gap-2">
          <span className="font-medium">{m.resource_category()}</span>
          <Pills
            label={m.resource_category()}
            options={categories}
            value={fields.category}
            onChange={(category) => set({ category })}
          />
        </div>
      )}
      {!manga && (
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
      )}
      <div className="flex flex-col gap-1">
        <Label className="cursor-pointer gap-2.5 font-normal">
          <Checkbox checked={fields.r18} onCheckedChange={(r18) => set({ r18 })} />
          {m.resource_r18()}
        </Label>
        <p className="pl-[26px] text-[13px] text-subtle-foreground">{m.resource_r18_hint()}</p>
      </div>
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
