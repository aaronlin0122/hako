import { cn } from '@/lib/cn';
import { formatBytes } from '@/lib/format';

export type Mode = 'link' | 'copy' | 'move';

type ModePickerProps = {
  mode: Mode;
  onChange: (mode: Mode) => void;
  sameVolume: boolean;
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
  totalBytes,
  freeBytes,
  fileCount,
  target,
  inLibrary,
}: ModePickerProps) {
  const enough = freeBytes === 0 || totalBytes <= freeBytes;
  const options: { value: Mode; label: string; space: string; desc: string }[] = [
    {
      value: 'link',
      label: '連結',
      space: '不多佔空間',
      desc: '原檔留在原處，媒體庫裡放的是連結。同一顆硬碟用硬連結；跨硬碟用符號連結，原檔被移走就會「來源遺失」。',
    },
    {
      value: 'copy',
      label: '複製',
      space: `多佔 ${formatBytes(totalBytes)}`,
      desc: '複製一份進媒體庫，原檔留著。兩邊各自獨立，刪哪一邊都不影響另一邊。',
    },
    {
      value: 'move',
      label: '移動',
      space: '不多佔空間',
      desc: '把原檔搬進媒體庫，原本的資料夾裡就沒有了。同一顆硬碟瞬間完成；跨硬碟會先複製、核對完才刪原檔。',
    },
  ];

  const note = {
    link: sameVolume
      ? '來源和媒體庫在同一顆硬碟，會用硬連結：不多佔空間，原檔也保留。'
      : '來源在另一顆硬碟，會用符號連結：原檔被刪除或搬走，這裡就會顯示「來源遺失」。',
    copy: `會複製 ${fileCount} 個檔案，共 ${formatBytes(totalBytes)}；媒體庫那顆硬碟${
      freeBytes > 0 ? `剩 ${formatBytes(freeBytes)}，${enough ? '夠用' : '不夠'}` : '的剩餘空間不明'
    }。`,
    move: sameVolume
      ? '來源和媒體庫在同一顆硬碟，搬移是瞬間完成。匯入後原資料夾裡的這些檔案就沒有了。'
      : '跨硬碟會先複製、核對完才刪原檔，中途失敗原檔不動。',
  }[mode];

  const afterDelete = {
    link: '之後在 hako 刪除它：只移除連結，原檔不動。',
    copy: '之後在 hako 刪除它：刪掉媒體庫裡的複本（先放 hako 回收區 30 天），原檔不動。',
    move: '之後在 hako 刪除它：檔案先放 hako 回收區 30 天，之後真的刪除。',
  }[mode];

  if (inLibrary) {
    return (
      <section className="flex flex-col gap-2">
        <h2 className="font-semibold">檔案怎麼放進媒體庫</h2>
        <p className="text-fg-muted">它已經在媒體庫裡，會直接移到整理好的位置，不多佔空間。</p>
        <span className="font-mono text-[13px] text-fg">→ {target}/</span>
      </section>
    );
  }

  return (
    <section className="flex flex-col gap-4">
      <h2 className="font-semibold">檔案怎麼放進媒體庫</h2>
      <div role="radiogroup" aria-label="匯入方式" className="grid gap-3 md:grid-cols-3">
        {options.map((o) => {
          const on = o.value === mode;
          return (
            <button
              key={o.value}
              type="button"
              role="radio"
              aria-checked={on}
              onClick={() => onChange(o.value)}
              className={cn(
                'flex cursor-pointer flex-col gap-2 rounded-lg border p-4 text-left outline-none focus-visible:ring-2 focus-visible:ring-accent/50',
                on ? 'border-primary' : 'border-line hover:bg-hover',
              )}
            >
              <span className="flex items-center gap-2.5">
                <span
                  className={cn(
                    'grid size-4 place-items-center rounded-full border',
                    on ? 'border-primary' : 'border-fg-faint',
                  )}
                >
                  {on && <span className="size-2 rounded-full bg-primary" />}
                </span>
                <span className="font-semibold">{o.label}</span>
                <span className="ml-auto text-[13px] text-fg-subtle">{o.space}</span>
              </span>
              <span className="text-[13px] leading-relaxed text-fg-muted">{o.desc}</span>
            </button>
          );
        })}
      </div>
      <div className="flex flex-col gap-1 text-[13px] text-fg-muted">
        <span className="font-mono text-fg">→ {target}/</span>
        <span className={cn(mode === 'copy' && !enough && 'text-accent')}>{note}</span>
        <span>{afterDelete}</span>
      </div>
    </section>
  );
}
