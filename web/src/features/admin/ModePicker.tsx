import { cn } from 'cn';
import { InfoTip } from '@/components/ui/info-tip';
import { Label } from '@/components/ui/label';
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group';
import { formatBytes } from '@/lib/format';
import { m } from '@/paraglide/messages';

export type Mode = 'link' | 'copy' | 'move';

type ModePickerProps = {
  mode: Mode;
  onChange: (mode: Mode) => void;
  sameVolume: boolean;
  /** The library's drive can hold links. */
  linkable: boolean;
  totalBytes: number;
  freeBytes: number;
  fileCount: number;
  /** Where the files go, relative to the library root. */
  target: string;
  /** The source is already in the library, put there by hand: it can only be moved. */
  inLibrary: boolean;
};

/** The three ways a file gets into the library, with what each costs. */
export function ModePicker({
  mode,
  onChange,
  sameVolume,
  linkable,
  totalBytes,
  freeBytes,
  fileCount,
  target,
  inLibrary,
}: ModePickerProps) {
  const enough = freeBytes === 0 || totalBytes <= freeBytes;
  const options: { value: Mode; label: string; space: string; desc: string; disabled?: boolean }[] = [
    {
      value: 'link',
      label: m.mode_link(),
      space: m.mode_no_space(),
      desc: linkable ? m.mode_link_desc() : m.mode_link_unsupported(),
      disabled: !linkable,
    },
    {
      value: 'copy',
      label: m.mode_copy(),
      space: m.mode_copy_space({ size: formatBytes(totalBytes) }),
      desc: m.mode_copy_desc(),
    },
    {
      value: 'move',
      label: m.mode_move(),
      space: m.mode_no_space(),
      desc: m.mode_move_desc(),
    },
  ];

  const note = {
    link: sameVolume ? m.mode_link_same() : m.mode_link_other(),
    copy:
      freeBytes > 0
        ? (enough ? m.mode_copy_enough : m.mode_copy_short)({
            count: fileCount,
            size: formatBytes(totalBytes),
            free: formatBytes(freeBytes),
          })
        : m.mode_copy_unknown({ count: fileCount, size: formatBytes(totalBytes) }),
    move: sameVolume ? m.mode_move_same() : m.mode_move_other(),
  }[mode];

  const afterDelete = {
    link: m.mode_delete_link(),
    copy: m.mode_delete_copy(),
    move: m.mode_delete_move(),
  }[mode];

  if (inLibrary) {
    return (
      <section className="flex flex-col gap-2">
        <h2 className="font-semibold">{m.mode_title()}</h2>
        <p className="text-muted-foreground">{m.mode_in_library()}</p>
        <span className="font-mono text-[13px] text-foreground">→ {target}/</span>
      </section>
    );
  }

  return (
    <section className="flex flex-col gap-4">
      <h2 className="font-semibold">{m.mode_title()}</h2>
      <RadioGroup
        aria-label={m.mode_label()}
        value={mode}
        onValueChange={(v) => onChange(v)}
        className="gap-3 md:grid-cols-3"
      >
        {options.map((o) => (
          <Label
            key={o.value}
            className="flex cursor-pointer flex-col items-stretch gap-2 rounded-lg border border-border p-4 leading-normal font-normal hover:bg-accent has-data-checked:border-foreground has-data-checked:hover:bg-transparent has-data-disabled:cursor-not-allowed has-data-disabled:opacity-60 has-data-disabled:hover:bg-transparent"
          >
            <span className="flex items-center gap-2.5">
              <RadioGroupItem value={o.value} disabled={o.disabled} />
              <span className="font-semibold">{o.label}</span>
              <span className="ml-auto text-[13px] text-subtle-foreground">{o.space}</span>
            </span>
            <span className="text-[13px] leading-relaxed text-muted-foreground">{o.desc}</span>
          </Label>
        ))}
      </RadioGroup>
      <div className="flex flex-col gap-1 text-[13px] text-muted-foreground">
        <span className="font-mono text-foreground">→ {target}/</span>
        <span className={cn(mode === 'copy' && !enough && 'text-destructive')}>
          {note}
          {mode === 'link' && <InfoTip>{m.mode_link_more()}</InfoTip>}
          {mode === 'move' && <InfoTip>{m.mode_move_more()}</InfoTip>}
        </span>
        <span>{afterDelete}</span>
      </div>
    </section>
  );
}
