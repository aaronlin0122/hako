import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Download, Ellipsis } from 'lucide-react';
import { $api, errorMessage, type MangaVolume } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';

type VolumeMenuProps = {
  volume: MangaVolume;
  /** Whether the viewer may save the volume's file. */
  canDownload: boolean;
  className?: string;
};

/** A small menu on a volume to mark it read or not without opening it, and to save it. */
export function VolumeMenu({ volume, canDownload, className }: VolumeMenuProps) {
  const [open, setOpen] = useState(false);
  const queryClient = useQueryClient();
  const mark = $api.useMutation('put', '/manga/volumes/{id}/read', {
    onSuccess: async () => {
      setOpen(false);
      await invalidatePaths(queryClient, '/manga');
    },
  });
  const read = !(volume.finished || volume.started);
  return (
    <DropdownMenu
      open={open}
      onOpenChange={(o) => {
        setOpen(o);
        // A failure from before is not this time's.
        if (o) mark.reset();
      }}
    >
      <DropdownMenuTrigger
        aria-label={m.manga_volume_menu()}
        className={cn(
          'grid size-8 cursor-pointer pointer-coarse:size-tap place-items-center rounded-full bg-scrim/60 text-on-scrim backdrop-blur hover:bg-scrim/80',
          className,
        )}
      >
        <Ellipsis size={18} />
      </DropdownMenuTrigger>
      <DropdownMenuContent>
        <DropdownMenuItem
          closeOnClick={false}
          disabled={mark.isPending}
          onClick={() => mark.mutate({ params: { path: { id: volume.id } }, body: { read } })}
        >
          {read ? m.manga_mark_read() : m.manga_mark_unread()}
        </DropdownMenuItem>
        {canDownload && (
          <DropdownMenuItem render={<a href={`/api/manga/volumes/${volume.id}/download`} download />}>
            <Download />
            {m.manga_download_volume()}
          </DropdownMenuItem>
        )}
        {mark.error && <p className="px-3 py-1.5 text-[13px] text-destructive">{errorMessage(mark.error)}</p>}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
