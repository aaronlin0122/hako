import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Download, List } from 'lucide-react';
import { cn } from 'cn';
import type { ResourceFile } from '@/api/client';
import { Button, buttonVariants } from '@/components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { FilePath } from '@/components/ui/file-path';
import { Pills } from '@/components/ui/pills';
import { formatBytes } from '@/lib/format';
import { useLast } from '@/lib/use-last';
import { m } from '@/paraglide/messages';
import { type Chapter, chapters } from './chapters';
import { decodeText, isSimplified } from './decodeText';
import { keepReadingPlace, readingPlace } from './reading';

/** What the encoding and the script are told from. */
const SAMPLE_BYTES = 64 << 10;
/** How much of the file a part is, and how many parts are read at most: the server's TextPart and TextParts. */
const PART_BYTES = 1 << 20;
const PARTS = 64;
/** How many parts the table of contents reads in for chapters further on. */
const CONTENTS_PARTS = 8;

type TextViewerProps = {
  /** The file shown, or undefined while closed. */
  file: ResourceFile | undefined;
  onClose: () => void;
  href: (f: ResourceFile) => string;
};

/** A text file read in the page: a novel, a readme, subtitles. A long one comes a megabyte at a time as it is read. */
export function TextViewer({ file: open, onClose, href }: TextViewerProps) {
  const file = useLast(open);
  const url = file && href(file);
  const sample = useQuery({
    queryKey: ['file-text-sample', url, file?.addedAt],
    enabled: url !== undefined,
    staleTime: Infinity,
    queryFn: async ({ signal }) => {
      const res = await fetch(`${url!}?view=page`, { headers: { Range: `bytes=0-${SAMPLE_BYTES - 1}` }, signal });
      if (!res.ok) throw new Error(res.statusText);
      const { text, charset } = decodeText(new Uint8Array(await res.arrayBuffer()));
      return { charset, simplified: isSimplified(text) };
    },
  });

  // Simplified Chinese reads in Traditional characters unless the reader
  // asks for the original, which holds for this file until another opens.
  const simplified = sample.data?.simplified ?? false;
  const [choice, setChoice] = useState<{ url: string; traditional: boolean }>();
  const traditional = simplified && (choice && choice.url === url ? choice.traditional : true);
  const view = traditional ? 'traditional' : 'text';
  const size = file?.size ?? 0;
  const text = useInfiniteQuery({
    queryKey: ['file-text', url, file?.addedAt, view, sample.data?.charset],
    enabled: sample.data !== undefined,
    staleTime: Infinity,
    retry: false,
    initialPageParam: 0,
    queryFn: async ({ pageParam, signal }) => {
      const res = await fetch(`${url!}?view=${view}&charset=${sample.data!.charset}&part=${pageParam}`, { signal });
      if (!res.ok) throw new Error(res.statusText);
      return res.text();
    },
    getNextPageParam: (_last, all) => (all.length * PART_BYTES < size && all.length < PARTS ? all.length : undefined),
  });
  const pages = text.data?.pages;
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = text;
  const more = () => {
    if (hasNextPage && !isFetchingNextPage) void fetchNextPage();
  };

  const body = useMemo(() => pages?.join('') ?? '', [pages]);
  const headings = useMemo(() => chapters(body), [body]);

  // The table of contents: opening it reads in the parts after this one
  // (up to CONTENTS_PARTS) for their chapters first.
  const [contents, setContents] = useState<{ url: string; open: boolean }>();
  const contentsAsked = contents !== undefined && contents.url === url;
  const contentsOpen = contentsAsked && contents.open;
  const wanted = contentsAsked ? CONTENTS_PARTS : 1;
  const [current, setCurrent] = useState(0);

  // A novel opens where it was left, in this browser, with as many parts as
  // were read then: the text is in place by the time it is shown.
  const place = url ? readingPlace(url) : undefined;
  const ready = pages !== undefined && (pages.length >= (place?.parts ?? 1) || !hasNextPage);
  const gathered = pages !== undefined && (pages.length >= wanted || !hasNextPage);
  useEffect(() => {
    if (pages && (!ready || !gathered) && hasNextPage && !isFetchingNextPage && !text.isError) void fetchNextPage();
  }, [pages, ready, gathered, hasNextPage, isFetchingNextPage, text.isError, fetchNextPage]);

  // Where the text goes once it is shown: the place reading stopped, or the chapter picked.
  const goTo = useRef<Chapter>(undefined);
  const restore = useCallback(
    (pre: HTMLPreElement | null) => {
      if (!pre || !url) return;
      const chapter = goTo.current;
      goTo.current = undefined;
      pre.scrollTop = chapter ? top(pre, chapter.at) : readingPlace(url).at * (pre.scrollHeight - pre.clientHeight);
    },
    [url],
  );
  const pre = useRef<HTMLPreElement>(null);
  const openContents = () => {
    if (!url) return;
    // The chapter being read is marked in the list.
    const shown = pre.current;
    const at = shown ? shown.scrollTop + 1 : 0;
    let lo = 0;
    let hi = headings.length - 1;
    while (shown && lo < hi) {
      const mid = Math.ceil((lo + hi) / 2);
      if (top(shown, headings[mid]!.at) <= at) lo = mid;
      else hi = mid - 1;
    }
    setCurrent(lo);
    setContents({ url, open: true });
  };
  const pick = (chapter: Chapter) => {
    goTo.current = chapter;
    if (url) setContents({ url, open: false });
  };
  const saving = useRef<ReturnType<typeof setTimeout>>(undefined);
  const onScroll = (pre: HTMLPreElement) => {
    const max = pre.scrollHeight - pre.clientHeight;
    // The next part comes before the end of this one is reached.
    if (max - pre.scrollTop < 2 * pre.clientHeight) more();
    clearTimeout(saving.current);
    saving.current = setTimeout(() => {
      if (url && pages && max > 0)
        keepReadingPlace(url, { at: pre.scrollTop / max, parts: pages.length }, !hasNextPage);
    }, 300);
  };
  const read = Math.min(size, (pages?.length ?? 0) * PART_BYTES);

  return (
    <Dialog open={open !== undefined} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="flex flex-col gap-3 sm:max-w-[820px]">
        {file && (
          <>
            <DialogTitle className="min-w-0 pr-10 text-[15px] font-medium break-all">
              <FilePath name={file.name} />
            </DialogTitle>
            {sample.isError || (text.isError && !ready) ? (
              <p role="alert" className="text-destructive">
                {m.resource_text_unreadable()}
              </p>
            ) : !ready || (contentsOpen && !gathered) ? (
              <p className="text-subtle-foreground">{m.common_loading()}</p>
            ) : contentsOpen ? (
              <nav
                aria-label={m.resource_text_contents()}
                className="min-h-0 flex-1 overflow-auto rounded-md border border-border-soft p-1"
              >
                {headings.map((chapter, i) => (
                  <button
                    key={chapter.at}
                    type="button"
                    ref={i === current ? (b) => b?.scrollIntoView({ block: 'center' }) : undefined}
                    aria-current={i === current ? 'location' : undefined}
                    onClick={() => pick(chapter)}
                    className={cn(
                      'block w-full truncate rounded px-3 py-2 text-left text-[14px] hover:bg-accent',
                      i === current && 'bg-accent font-medium',
                    )}
                  >
                    {chapter.title}
                  </button>
                ))}
              </nav>
            ) : (
              <pre
                ref={(el) => {
                  pre.current = el;
                  restore(el);
                }}
                onScroll={(e) => onScroll(e.currentTarget)}
                className="min-h-0 flex-1 overflow-auto rounded-md bg-muted p-4 font-reading text-[14px] leading-relaxed break-words whitespace-pre-wrap"
              >
                {body}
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
              {ready && headings.length > 0 && (
                <Button
                  variant="outline"
                  size="sm"
                  aria-pressed={contentsOpen}
                  onClick={() => (contentsOpen ? url && setContents({ url, open: false }) : openContents())}
                >
                  <List />
                  {contentsOpen ? m.resource_text_back() : m.resource_text_contents()}
                </Button>
              )}
              {ready && hasNextPage ? (
                <Button variant="ghost" size="sm" onClick={more} disabled={isFetchingNextPage}>
                  {m.resource_text_more({ read: formatBytes(read), size: formatBytes(size) })}
                </Button>
              ) : (
                ready &&
                read < size && (
                  <span className="text-[13px] text-subtle-foreground">
                    {m.resource_text_cut({ shown: formatBytes(read) })}
                  </span>
                )
              )}
              <span className="flex-1" />
              <a href={url} download className={buttonVariants({ variant: 'outline', size: 'sm' })}>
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

/** How far down pre's text the character at index at is, in its scroll. */
function top(pre: HTMLPreElement, at: number): number {
  const node = pre.firstChild;
  if (!(node instanceof Text)) return 0;
  const range = document.createRange();
  range.setStart(node, Math.min(at, node.length));
  return (
    range.getBoundingClientRect().top -
    pre.getBoundingClientRect().top +
    pre.scrollTop -
    parseFloat(getComputedStyle(pre).paddingTop)
  );
}
