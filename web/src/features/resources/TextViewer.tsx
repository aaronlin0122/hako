import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { AArrowDown, AArrowUp, Download, List } from 'lucide-react';
import { flushSync } from 'react-dom';
import { cn } from 'cn';
import type { ResourceFile } from '@/api/client';
import { Button, buttonVariants } from '@/components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { FilePath } from '@/components/ui/file-path';
import { Pills } from '@/components/ui/pills';
import { Facts } from '@/components/ui/facts';
import { formatBytes, formatPercent } from '@/lib/format';
import { useLast } from '@/lib/use-last';
import { m } from '@/paraglide/messages';
import { type Chapter, chapters } from './chapters';
import { TEXT_SIZES, keepReadingPlace, keepTextSize, readingPlace, textSize } from './reading';
import { PART_BYTES, useTextParts } from './textParts';

/** How many parts the table of contents reads in for chapters further on. */
const CONTENTS_PARTS = 8;

type TextViewerProps = {
  /** The file shown, or undefined while closed. */
  file: ResourceFile | undefined;
  onClose: () => void;
  href: (f: ResourceFile) => string;
  /** Whether the reader may save the file. */
  canDownload: boolean;
  /** Whether where reading stopped is kept; not where texts are only checked, as in review. */
  keepPlace: boolean;
};

/** A text file read in the page: a novel, a readme, subtitles. A long one comes a megabyte at a time as it is read. */
export function TextViewer({ file: open, onClose, href, keepPlace, canDownload }: TextViewerProps) {
  const file = useLast(open);
  const url = file && href(file);
  const size = file?.size ?? 0;
  const { text, sampleFailed, simplified, traditional, setTraditional } = useTextParts(file, url, open !== undefined);
  const pages = text.data?.pages;
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = text;
  const more = () => {
    if (hasNextPage && !isFetchingNextPage) void fetchNextPage();
  };

  // Each part is drawn on its own: one more does not lay out again the
  // megabytes before it.
  const length = useMemo(() => pages?.reduce((n, p) => n + p.length, 0) ?? 0, [pages]);
  const read = Math.min(size, (pages?.length ?? 0) * PART_BYTES);
  const headings = useMemo(() => chapters(pages ?? []), [pages]);

  // The table of contents: opening it reads in the parts after this one
  // (up to CONTENTS_PARTS) for their chapters first.
  const [contents, setContents] = useState<{ url: string; open: boolean }>();
  const contentsAsked = contents !== undefined && contents.url === url;
  const contentsOpen = contentsAsked && contents.open;
  const wanted = contentsAsked ? CONTENTS_PARTS : 1;
  const [current, setCurrent] = useState(0);

  // A novel opens where it was left, in this browser, with as many parts as
  // that needs: the text is in place by the time it is shown. A part that
  // fails to load leaves the text before it to read.
  const place = url ? readingPlace(url) : undefined;
  const loaded = pages !== undefined && (!hasNextPage || text.isError);
  const ready = pages !== undefined && (pages.length >= (place?.parts ?? 1) || loaded);
  const gathered = pages !== undefined && (pages.length >= wanted || loaded);
  useEffect(() => {
    if (pages && (!ready || !gathered) && hasNextPage && !isFetchingNextPage && !text.isError) void fetchNextPage();
  }, [pages, ready, gathered, hasNextPage, isFetchingNextPage, text.isError, fetchNextPage]);

  // The contents open at the chapter being read. Stable, so a page drawn
  // again while they are open does not pull focus back to it.
  const showCurrent = useCallback((b: HTMLButtonElement | null) => {
    b?.focus({ preventScroll: true });
    b?.scrollIntoView({ block: 'center' });
  }, []);

  const box = useRef<HTMLDivElement>(null);

  // Where the reader is: the chapter, and how far through the file.
  const [where, setWhere] = useState<{ url: string; chapter: string | undefined; through: number }>();

  // The place is kept as the character at the top, with the parts it is in.
  const latest = useRef({ url, pages, whole: !hasNextPage, headings, length, through: 0, keepPlace });
  useEffect(() => {
    latest.current = {
      url,
      pages,
      whole: !hasNextPage,
      headings,
      length,
      through: size > 0 ? read / size : 1,
      keepPlace,
    };
  });
  const saving = useRef<ReturnType<typeof setTimeout>>(undefined);
  const save = useCallback(() => {
    clearTimeout(saving.current);
    const el = box.current;
    const { url, pages, whole, headings, length, through, keepPlace } = latest.current;
    if (!el?.isConnected || !url || !pages) return;
    const char = charAt(el);
    const end = whole && el.scrollTop >= el.scrollHeight - el.clientHeight - 2;
    // The parts read in are about that much of the file.
    const far = end ? 1 : length > 0 ? (char / length) * through : 0;
    // A text of a few screens, as a readme, needs no telling where in it one is.
    const long = !whole || el.scrollHeight > 3 * el.clientHeight;
    setWhere(long ? { url, chapter: headings.findLast((h) => h.at <= char)?.title, through: far } : undefined);
    if (!keepPlace) return;
    // Opened without all the parts the place is in, one having failed to
    // load: the place is not where the text stops, and is kept as it was.
    const left = readingPlace(url);
    if (left && !whole && pages.length < left.parts) return;
    let parts = 0;
    for (let len = 0; parts < pages.length && len <= char; parts++) len += pages[parts]!.length;
    keepReadingPlace(url, char === 0 || end ? undefined : { char, parts: Math.max(1, parts), through: far });
  }, []);
  useEffect(() => () => clearTimeout(saving.current), []);

  // Where the text goes once it is shown: the chapter picked, or the place reading stopped.
  const goTo = useRef<Chapter>(undefined);
  // The place, when the part it is in failed to load: gone to once that part is in.
  const behind = useRef<number>(undefined);
  const partsIn = useRef(0);
  partsIn.current = pages?.length ?? 0;
  const show = useCallback(
    (el: HTMLDivElement | null) => {
      box.current = el;
      if (!el || !url) return;
      const left = readingPlace(url);
      behind.current = !goTo.current && left && partsIn.current < left.parts ? left.char : undefined;
      const at = goTo.current?.at ?? left?.char;
      goTo.current = undefined;
      el.scrollTop = at === undefined ? 0 : top(el, at);
      // The keys (Page Down, space, arrows) scroll the text, not the page behind.
      el.focus({ preventScroll: true });
      // Where it opened shows under the text once the page is drawn.
      clearTimeout(saving.current);
      saving.current = setTimeout(save, 300);
    },
    [url, save],
  );

  useEffect(() => {
    const el = box.current;
    if (behind.current === undefined || !el || !url || (pages?.length ?? 0) < (readingPlace(url)?.parts ?? 1)) return;
    el.scrollTop = top(el, behind.current);
    behind.current = undefined;
  }, [pages, url]);

  const onScroll = (el: HTMLDivElement) => {
    // The next part comes before the end of this one is reached.
    if (el.scrollHeight - el.clientHeight - el.scrollTop < 2 * el.clientHeight) more();
    clearTimeout(saving.current);
    saving.current = setTimeout(save, 300);
  };
  const close = () => {
    save();
    setContents(undefined);
    onClose();
  };

  const openContents = () => {
    if (!url) return;
    save();
    // The chapter being read is marked in the list.
    const shown = box.current;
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

  // The reader picks the size of the text; the place in it holds.
  const [fontSize, setFontSize] = useState(textSize);
  const sizeAt = TEXT_SIZES.indexOf(fontSize);
  const resize = (step: number) => {
    const next = TEXT_SIZES[sizeAt + step];
    const el = box.current;
    if (next === undefined || !el) return;
    const char = charAt(el);
    flushSync(() => setFontSize(next));
    el.scrollTop = top(el, char);
    keepTextSize(next);
  };

  const tools = ready && (
    <div className="flex shrink-0 items-center">
      {headings.length > 0 && (
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={m.resource_text_contents()}
          aria-pressed={contentsOpen}
          className="aria-pressed:bg-accent"
          onClick={() => (contentsOpen ? url && setContents({ url, open: false }) : openContents())}
        >
          <List />
        </Button>
      )}
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={m.resource_text_smaller()}
        disabled={contentsOpen || sizeAt <= 0}
        onClick={() => resize(-1)}
      >
        <AArrowDown />
      </Button>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={m.resource_text_larger()}
        disabled={contentsOpen || sizeAt >= TEXT_SIZES.length - 1}
        onClick={() => resize(1)}
      >
        <AArrowUp />
      </Button>
    </div>
  );

  return (
    <Dialog open={open !== undefined} onOpenChange={(open) => !open && close()}>
      <DialogContent className="flex flex-col gap-3 sm:max-w-[820px]">
        {file && (
          <>
            <div className="flex min-w-0 items-center gap-2 pr-10">
              <DialogTitle className="min-w-0 flex-1 text-[15px] font-medium wrap-anywhere">
                <FilePath name={file.name} />
              </DialogTitle>
              {tools}
            </div>
            {sampleFailed || (text.isError && !text.isFetching && !pages) ? (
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
                    ref={i === current ? showCurrent : undefined}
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
              <div
                ref={show}
                tabIndex={-1}
                onScroll={(e) => onScroll(e.currentTarget)}
                className="min-h-0 flex-1 overflow-auto rounded-md bg-muted p-4 outline-none"
              >
                <div style={{ fontSize }} className="font-reading leading-relaxed break-words whitespace-pre-wrap">
                  {pages?.map((part, i) => (
                    // Parts only ever come after those read in.
                    // eslint-disable-next-line react/no-array-index-key
                    <div key={i}>{part}</div>
                  ))}
                </div>
                {hasNextPage ? (
                  <>
                    <Button variant="outline" size="sm" className="mt-4" onClick={more} disabled={isFetchingNextPage}>
                      {m.resource_text_more({ read: formatBytes(read), size: formatBytes(size) })}
                    </Button>
                    {text.isFetchNextPageError && !isFetchingNextPage && (
                      <p role="alert" className="mt-2 text-[13px] text-destructive">
                        {m.resource_text_part_failed()}
                      </p>
                    )}
                  </>
                ) : (
                  read < size && (
                    <p className="mt-4 text-[13px] text-subtle-foreground">
                      {m.resource_text_cut({ shown: formatBytes(read) })}
                    </p>
                  )
                )}
              </div>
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
                  onChange={(v) => setTraditional(v === 'traditional')}
                />
              )}
              {/* A phone gives where the reader is a line of its own, over the buttons. */}
              <span className="min-w-0 flex-1 truncate text-[13px] text-subtle-foreground tabular-nums max-sm:order-first max-sm:basis-full">
                {where && where.url === url && !contentsOpen && (
                  <Facts items={[formatPercent(where.through), where.chapter]} />
                )}
              </span>
              {canDownload && (
                <a
                  href={url}
                  download
                  className={buttonVariants({ variant: 'outline', size: 'sm', className: 'ml-auto' })}
                >
                  <Download />
                  {m.resource_download()}
                </a>
              )}
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}

/** The parts of the text in the scrolling box, each one text node. */
function partsOf(box: HTMLDivElement): Text[] {
  const out: Text[] = [];
  for (const part of box.firstElementChild?.children ?? []) {
    if (part.firstChild instanceof Text && part.firstChild.length > 0) out.push(part.firstChild);
  }
  return out;
}

/** How many characters the text in box has. */
function lengthOf(box: HTMLDivElement): number {
  return partsOf(box).reduce((n, t) => n + t.length, 0);
}

/** The text node holding the character at index at of the whole text, and its index there; the last one past the end. */
function locate(box: HTMLDivElement, at: number): [Text, number] | undefined {
  const parts = partsOf(box);
  for (const node of parts) {
    if (at < node.length) return [node, at];
    at -= node.length;
  }
  const last = parts.at(-1);
  return last && [last, last.length - 1];
}

/** How far down box's text the character at index at is, in its scroll. */
function top(box: HTMLDivElement, at: number): number {
  const found = locate(box, Math.max(0, at));
  if (!found) return 0;
  const [node] = found;
  // A collapsed range has no box in some browsers, nor has a line break in
  // others: measure a character, the one before a break.
  let from = found[1];
  if (from > 0 && node.data[from] === '\n') from--;
  const range = document.createRange();
  range.setStart(node, from);
  range.setEnd(node, from + 1);
  // The dialog is scaled while it opens: the page's measures are scaled with it.
  const rect = box.getBoundingClientRect();
  const scale = rect.height > 0 ? box.offsetHeight / rect.height : 1;
  return (
    (range.getBoundingClientRect().top - rect.top) * scale +
    box.scrollTop -
    parseFloat(getComputedStyle(box).paddingTop)
  );
}

/** The index of the first character on the line at the top of box's scroll. */
function charAt(box: HTMLDivElement): number {
  const length = lengthOf(box);
  if (length === 0 || box.scrollTop <= 0) return 0;
  const y = box.scrollTop + 1;
  let lo = 0;
  let hi = length - 1;
  while (lo < hi) {
    const mid = Math.ceil((lo + hi) / 2);
    if (top(box, mid) <= y) lo = mid;
    else hi = mid - 1;
  }
  // Back to the start of that line, so it shows whole.
  const line = top(box, lo);
  while (lo > 0 && top(box, lo - 1) >= line - 1) lo--;
  return lo;
}
