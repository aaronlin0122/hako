import { useState } from 'react';
import type { ResourceFile } from '@/api/client';
import { Badge } from '@/components/ui/badge';
import { FilePath } from '@/components/ui/file-path';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';
import { fileIcon } from './fileKind';
import { openLabel } from './FilePreview';
import { R18Image } from '@/components/ui/r18-image';
import { useBlurR18 } from '@/features/auth/blur';

type FileGridProps = {
  files: ResourceFile[];
  href: (f: ResourceFile) => string;
  onOpen: (f: ResourceFile) => void;
  /** The picture looking through them stopped at, if it did. */
  left?: number | undefined;
  /** Whether a file that cannot be shown may be saved instead. */
  canDownload: boolean;
  /** Whether the resource is marked R18, its thumbnails blurred if the viewer chose so. */
  r18: boolean;
};

/** Pictures as thumbnails, to leaf through an art book; any other file as its icon. */
export function FileGrid({ files, href, onOpen, left, canDownload, r18 }: FileGridProps) {
  const blur = useBlurR18(r18);
  return (
    <ul className="grid grid-cols-3 gap-x-2.5 gap-y-4 sm:grid-cols-[repeat(auto-fill,minmax(168px,1fr))]">
      {files.map((f) => (
        <li key={f.id}>
          <Tile file={f} href={href} onOpen={onOpen} left={f.id === left} canDownload={canDownload} blur={blur} />
        </li>
      ))}
    </ul>
  );
}

function Tile({
  file,
  href,
  onOpen,
  left,
  canDownload,
  blur,
}: {
  file: ResourceFile;
  href: (f: ResourceFile) => string;
  onOpen: (f: ResourceFile) => void;
  left: boolean;
  canDownload: boolean;
  blur: boolean;
}) {
  // A picture too large for the grid, or unreadable, falls back to its icon.
  const [broken, setBroken] = useState(false);
  const Icon = fileIcon(file.name);
  const body = (
    <>
      <span
        className={cn(
          'relative flex aspect-square items-center justify-center overflow-hidden rounded-lg border border-border-soft bg-muted transition-opacity group-hover:opacity-85',
          left && 'ring-2 ring-primary',
        )}
      >
        {file.preview === 'image' && !broken ? (
          <R18Image
            blur={blur}
            src={`${href(file)}?view=thumb`}
            alt=""
            loading="lazy"
            decoding="async"
            onError={() => setBroken(true)}
            className="size-full object-cover"
          />
        ) : (
          <Icon size={32} strokeWidth={1.5} aria-hidden className="text-subtle-foreground" />
        )}
        {left && (
          <Badge variant="scrim" className="absolute top-1.5 left-1.5">
            {m.resource_pictures_left()}
          </Badge>
        )}
      </span>
      <span className="line-clamp-2 text-[13px] wrap-anywhere">
        <FilePath name={file.name} />
      </span>
    </>
  );
  const className =
    'group flex w-full cursor-pointer flex-col gap-1.5 rounded-lg text-left outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background';
  if (file.preview === 'none') {
    if (!canDownload) return <div className={className}>{body}</div>;
    return (
      <a href={href(file)} download aria-label={m.resource_download_file({ name: file.name })} className={className}>
        {body}
      </a>
    );
  }
  return (
    <button
      type="button"
      onClick={() => onOpen(file)}
      aria-label={left ? m.resource_view_file_left({ name: file.name }) : openLabel(file)}
      className={className}
    >
      {body}
    </button>
  );
}
