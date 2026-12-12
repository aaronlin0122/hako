import { useState } from 'react';
import type { ResourceFile } from '@/api/client';
import { FilePath } from '@/components/ui/file-path';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';
import { ImageViewer } from './ImageViewer';
import { TextViewer } from './TextViewer';

/** Opens a resource's pictures and text files in the page; render `viewers` once beside the list. */
export function useFilePreview(files: ResourceFile[], href: (f: ResourceFile) => string) {
  const images = files.filter((f) => f.preview === 'image');
  const [image, setImage] = useState<number>();
  const [text, setText] = useState<ResourceFile>();
  const open = (f: ResourceFile) => (f.preview === 'image' ? setImage(images.indexOf(f)) : setText(f));
  const viewers = (
    <>
      <ImageViewer images={images} index={image} onIndex={setImage} href={href} />
      <TextViewer file={text} onClose={() => setText(undefined)} href={href} />
    </>
  );
  return { open, viewers };
}

/** A file's path in a list: a button that opens it when the page can show it. */
export function FileName({
  file,
  onOpen,
  className,
}: {
  file: ResourceFile;
  onOpen: (f: ResourceFile) => void;
  className?: string;
}) {
  if (file.preview === 'none') {
    return (
      <span className={className}>
        <FilePath name={file.name} />
      </span>
    );
  }
  return (
    <button
      type="button"
      onClick={() => onOpen(file)}
      aria-label={m.resource_view_file({ name: file.name })}
      className={cn('cursor-pointer text-left hover:underline hover:underline-offset-4', className)}
    >
      <FilePath name={file.name} />
    </button>
  );
}
