import { Disc3 } from 'lucide-react';
import { useState } from 'react';
import { cn } from 'cn';
import { R18Image } from '@/components/ui/r18-image';
import { useBlurR18 } from '@/features/auth/blur';

type AlbumCoverProps = {
  album: { id: number; r18: boolean };
  className?: string;
};

/** An album's square picture from its folder; a disc where it has none. */
export function AlbumCover({ album, className }: AlbumCoverProps) {
  const blur = useBlurR18(album.r18);
  const [missing, setMissing] = useState(false);
  return (
    <div className={cn('relative aspect-square overflow-hidden rounded-lg bg-muted', className)}>
      {missing ? (
        <div className="grid size-full place-items-center text-faint-foreground">
          <Disc3 className="size-1/3" aria-hidden />
        </div>
      ) : (
        <R18Image
          blur={blur}
          src={`/api/music/albums/${album.id}/cover`}
          alt=""
          loading="lazy"
          onError={() => setMissing(true)}
          className="size-full object-cover"
        />
      )}
    </div>
  );
}
