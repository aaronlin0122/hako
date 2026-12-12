import { useQuery } from '@tanstack/react-query';
import { useCallback, useRef, useState } from 'react';
import { Download } from 'lucide-react';
import type { ResourceFile } from '@/api/client';
import { buttonVariants } from '@/components/ui/button';
import { Pills } from '@/components/ui/pills';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { FilePath } from '@/components/ui/file-path';
import { formatBytes } from '@/lib/format';
import { useLast } from '@/lib/use-last';
import { m } from '@/paraglide/messages';
import { decodeText, isSimplified } from './decodeText';
import { keepReadingPlace, readingPlace } from './reading';

/** How much of a text file is shown: a long novel, without loading a log of gigabytes. The server reads as much for view=traditional. */
const SHOWN_BYTES = 1 << 20;

type TextViewerProps = {
  /** The file shown, or undefined while closed. */
  file: ResourceFile | undefined;
  onClose: () => void;
  href: (f: ResourceFile) => string;
};

/** A text file read in the page: a novel, a readme, subtitles. */
export function TextViewer({ file: open, onClose, href }: TextViewerProps) {
  const file = useLast(open);
  const url = file && `${href(file)}?view=page`;
  const text = useQuery({
    queryKey: ['file-text', url, file?.addedAt],
    enabled: url !== undefined,
    staleTime: Infinity,
    queryFn: async ({ signal }) => {
      const res = await fetch(url!, { headers: { Range: `bytes=0-${SHOWN_BYTES - 1}` }, signal });
      if (!res.ok) throw new Error(res.statusText);
      return decodeText(new Uint8Array(await res.arrayBuffer()));
    },
  });

  // Simplified Chinese reads in Traditional characters unless the reader
  // asks for the original, which holds for this file until another opens.
  const simplified = text.data !== undefined && isSimplified(text.data.text);
  const [choice, setChoice] = useState<{ url: string; traditional: boolean }>();
  const traditional = simplified && (choice && choice.url === url ? choice.traditional : true);
  const charset = text.data?.charset;
  const converted = useQuery({
    queryKey: ['file-text-traditional', url, file?.addedAt],
    enabled: traditional,
    staleTime: Infinity,
    // Failing, the original shows at once.
    retry: false,
    queryFn: async ({ signal }) => {
      const res = await fetch(`${href(file!)}?view=traditional&charset=${charset}`, { signal });
      if (!res.ok) throw new Error(res.statusText);
      return res.text();
    },
  });
  // Not converted after all: the original is still worth reading.
  const shown = traditional && !converted.isError ? converted.data : text.data?.text;

  // A novel opens where it was left, in this browser: the text is in place
  // by the time it is shown, each time the dialog opens.
  const restore = useCallback(
    (pre: HTMLPreElement | null) => {
      if (pre && url) pre.scrollTop = readingPlace(url) * (pre.scrollHeight - pre.clientHeight);
    },
    [url],
  );
  const saving = useRef<ReturnType<typeof setTimeout>>(undefined);
  const onScroll = (pre: HTMLPreElement) => {
    clearTimeout(saving.current);
    saving.current = setTimeout(() => {
      const max = pre.scrollHeight - pre.clientHeight;
      if (url && max > 0) keepReadingPlace(url, pre.scrollTop / max);
    }, 300);
  };

  return (
    <Dialog open={open !== undefined} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="gap-3 sm:max-w-[820px]">
        {file && (
          <>
            <DialogTitle className="min-w-0 pr-10 text-[15px] font-medium break-all">
              <FilePath name={file.name} />
            </DialogTitle>
            {text.isPending || (shown === undefined && !text.isError) ? (
              <p className="text-subtle-foreground">{m.common_loading()}</p>
            ) : text.isError ? (
              <p role="alert" className="text-destructive">
                {m.resource_text_unreadable()}
              </p>
            ) : (
              <pre
                ref={restore}
                onScroll={(e) => onScroll(e.currentTarget)}
                className="max-h-[calc(100dvh-12rem)] overflow-auto rounded-md bg-muted p-4 font-sans text-[14px] leading-relaxed break-words whitespace-pre-wrap"
              >
                {shown}
              </pre>
            )}
            <div className="flex flex-wrap items-center gap-3">
              {simplified && (
                <Pills
                  label={m.resource_text_script()}
                  options={[
                    { value: 'traditional', label: m.resource_text_traditional() },
                    { value: 'original', label: m.resource_text_original() },
                  ]}
                  value={traditional ? 'traditional' : 'original'}
                  onChange={(v) => url && setChoice({ url, traditional: v === 'traditional' })}
                />
              )}
              {file.size > SHOWN_BYTES && (
                <span className="text-[13px] text-subtle-foreground">
                  {m.resource_text_cut({ shown: formatBytes(SHOWN_BYTES) })}
                </span>
              )}
              <span className="flex-1" />
              <a href={href(file)} download className={buttonVariants({ variant: 'outline', size: 'sm' })}>
                <Download />
                {m.resource_download()}
              </a>
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}
