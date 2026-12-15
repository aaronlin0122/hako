import { useSuspenseQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { Checkbox } from '@/components/ui/checkbox';
import { Label } from '@/components/ui/label';
import { m } from '@/paraglide/messages';

type RolePickerProps = { value: number[]; onChange: (roles: number[]) => void };

/** Ticks the roles a friend has beside 所有好友, which every friend has. */
export function RolePicker({ value, onChange }: RolePickerProps) {
  const { data: roles } = useSuspenseQuery($api.queryOptions('get', '/admin/roles'));
  const others = roles.filter((r) => !r.base);
  return (
    <fieldset className="flex flex-col gap-2.5">
      <legend className="pb-3 font-medium">{m.roles_pick()}</legend>
      <Label className="gap-2.5 font-normal text-muted-foreground">
        <Checkbox checked disabled />
        {m.roles_base()}
      </Label>
      {others.map((r) => (
        <Label key={r.id} className="cursor-pointer gap-2.5 font-normal">
          <Checkbox
            checked={value.includes(r.id)}
            onCheckedChange={(on) => onChange(on ? [...value, r.id] : value.filter((id) => id !== r.id))}
          />
          {r.name}
        </Label>
      ))}
      {others.length === 0 && (
        <p className="text-[13px] text-subtle-foreground">
          {m.roles_pick_none()}{' '}
          <Link to="/admin/roles" className="underline underline-offset-4">
            {m.roles_manage()}
          </Link>
        </p>
      )}
    </fieldset>
  );
}
