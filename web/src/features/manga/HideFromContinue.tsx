import { useQueryClient } from '@tanstack/react-query';
import { cn } from 'cn';
import { X } from 'lucide-react';
import { $api, errorMessage } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { m } from '@/paraglide/messages';

/** Where a card's remove button sits: its top corner, shown on hover or always on touch. */
export const hideCorner =
  'absolute top-2 right-2 opacity-0 group-focus-within:opacity-100 group-hover:opacity-100 [@media(hover:none)]:opacity-100';
/** Keeps a card's title out from under hideCorner's button, larger to touch. */
export const clearOfHide = 'pr-6 [@media(hover:none)]:pr-10';

/** Takes a series out of continue reading until it is read again. */
export function HideFromContinue({ seriesId, className }: { seriesId: number; className: string }) {
  const queryClient = useQueryClient();
  const hide = $api.useMutation('post', '/manga/series/{id}/hide-from-continue', {
    onSuccess: () => invalidatePaths(queryClient, '/manga'),
  });
  // No toast to report a failure in: the button says so by turning red.
  const failed = hide.isError ? errorMessage(hide.error) : undefined;
  return (
    <Button
      variant="ghost"
      size="icon-sm"
      aria-label={failed ?? m.manga_continue_hide()}
      title={failed ?? m.manga_continue_hide_hint()}
      disabled={hide.isPending}
      onClick={() => hide.mutate({ params: { path: { id: seriesId } } })}
      className={cn(className, failed && 'text-destructive hover:text-destructive')}
    >
      <X size={14} />
    </Button>
  );
}
