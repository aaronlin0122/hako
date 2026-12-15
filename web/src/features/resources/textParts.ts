import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import type { ResourceFile } from '@/api/client';
import { decodeText, isSimplified } from './decodeText';

/** What the encoding and the script are told from. */
const SAMPLE_BYTES = 64 << 10;
/** About how much of the file a part is, and how many parts are read at most: the server's TextPart and TextParts. */
export const PART_BYTES = 1 << 20;
const PARTS = 64;

/**
 * A text file's parts, read in as asked for, a megabyte at a time.
 * Simplified Chinese comes in Traditional characters unless the reader asks
 * for the original, which holds for this file until another opens.
 */
export function useTextParts(file: ResourceFile | undefined, url: string | undefined, shown: boolean) {
  const sample = useQuery({
    queryKey: ['file-text-sample', url, file?.addedAt],
    // Shown again, a file that failed is asked for again.
    enabled: url !== undefined && shown,
    staleTime: Infinity,
    // A file that is gone stays gone: say so at once.
    retry: false,
    queryFn: async ({ signal }) => {
      const res = await fetch(`${url!}?view=page`, { headers: { Range: `bytes=0-${SAMPLE_BYTES - 1}` }, signal });
      if (!res.ok) throw new Error(res.statusText);
      const { text, charset } = decodeText(new Uint8Array(await res.arrayBuffer()));
      return { charset, simplified: isSimplified(text) };
    },
  });

  const simplified = sample.data?.simplified ?? false;
  const [choice, setChoice] = useState<{ url: string; traditional: boolean }>();
  const traditional = simplified && (choice && choice.url === url ? choice.traditional : true);
  const view = traditional ? 'traditional' : 'text';
  const size = file?.size ?? 0;
  const text = useInfiniteQuery({
    queryKey: ['file-text', url, file?.addedAt, view, sample.data?.charset],
    enabled: sample.data !== undefined && shown,
    staleTime: Infinity,
    retry: false,
    initialPageParam: 0,
    queryFn: async ({ pageParam, signal }) => {
      const res = await fetch(`${url!}?view=${view}&charset=${sample.data!.charset}&part=${pageParam}`, { signal });
      if (!res.ok) throw new Error(res.statusText);
      return res.text();
    },
    // Parts run on to the end of a line, so the last can come early, empty.
    getNextPageParam: (last, all) =>
      last !== '' && all.length * PART_BYTES < size && all.length < PARTS ? all.length : undefined,
  });

  return {
    text,
    sampleFailed: sample.isError && !sample.isFetching,
    simplified,
    traditional,
    setTraditional: (traditional: boolean) => {
      if (url) setChoice({ url, traditional });
    },
  };
}
