import { useCallback, useEffect, useRef, useState } from 'react';
import type { ResourceFile } from '@/api/client';
import { FilePath } from '@/components/ui/file-path';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';
import { AudioBar, type Album } from './AudioBar';
import { keepAudioPlace, listeningPlace } from './listening';
import { ImageViewer } from './ImageViewer';
import { keepPicturePlace, lastRead, picturePlace, readingPlace } from './reading';
import { TextViewer } from './TextViewer';

/** Opens a resource's pictures, text and music in the page; render `viewers` once after the list. */
export function useFilePreview(
  files: ResourceFile[],
  href: (f: ResourceFile) => string,
  {
    keepPlace = true,
    album,
    reading,
    isBook = false,
    canDownload = true,
  }: {
    // Off where files are only checked, as in review: no picture or reading place is kept.
    keepPlace?: boolean;
    album?: Album | undefined;
    /** The text, by id, the page opens reading. */
    reading?: number | undefined;
    /** Whether the texts are the resource itself, a book: one left part way is offered to go on with. */
    isBook?: boolean | undefined;
    /** Whether the viewer may save the files; without, they are only shown. */
    canDownload?: boolean | undefined;
  } = {},
) {
  const images = files.filter((f) => f.preview === 'image');
  const tracks = files.filter((f) => f.preview === 'audio');
  const texts = files.filter((f) => f.preview === 'text');
  // One text that is the resource itself, as a novel, not a readme beside a program.
  const only = texts.length === 1 ? texts[0] : undefined;
  const novel = only && files.every((f) => f.size <= only.size) ? only : undefined;
  // The text of a book left part way last, as a volume of several.
  const lastURL = isBook ? lastRead(texts.map(href)) : undefined;
  const resume = texts.find((f) => href(f) === lastURL);
  const toRead = resume ?? novel;
  const [image, setImage] = useState<number>();
  const [text, setText] = useState<ResourceFile | undefined>(() => texts.find((f) => f.id === reading));
  const [track, setTrack] = useState<number>();
  const [failed, setFailed] = useState(false);
  const audioRef = useRef<HTMLAudioElement>(null);
  // Pages pass a new href each render; play stays the same function.
  const hrefRef = useRef(href);
  useEffect(() => {
    hrefRef.current = href;
  });
  // Called from the tap or the track's end itself: iOS plays only then.
  const play = useCallback(
    (f: ResourceFile | undefined) => {
      setTrack(f?.id);
      setFailed(false);
      const audio = audioRef.current;
      if (!audio) return;
      // Before the source changes, which forgets where the last one was.
      if (keepPlace) keepAudioPlace(audio);
      if (!f) {
        audio.pause();
        audio.removeAttribute('src');
        audio.load();
        return;
      }
      const url = hrefRef.current(f);
      audio.src = `${url}?view=page`;
      // A long track left part way carries on there, once its length is known.
      const at = listeningPlace(url);
      if (at !== undefined) {
        audio.addEventListener(
          'loadedmetadata',
          () => {
            if (audio.currentSrc.endsWith(`${url}?view=page`)) audio.currentTime = at;
          },
          { once: true },
        );
      }
      // Refused (no tap behind it): the controls are there to press play.
      audio.play().catch(() => {});
    },
    [keepPlace],
  );
  // Leaving the page keeps where the music was, as closing the bar does.
  useEffect(() => {
    const audio = audioRef.current;
    return () => {
      if (audio && keepPlace) keepAudioPlace(audio);
    };
  }, [keepPlace]);
  const book = images.map((f) => f.id);
  const show = (id: number | undefined) => {
    setImage(id);
    if (keepPlace && id !== undefined) keepPicturePlace(book, id);
  };
  const open = (f: ResourceFile) => {
    if (f.preview === 'image') show(f.id);
    else if (f.preview === 'audio') play(f);
    else setText(f);
  };
  const viewers = (
    <>
      <AudioBar
        audioRef={audioRef}
        tracks={tracks}
        playing={track}
        failed={failed}
        onPlay={play}
        onFail={() => setFailed(true)}
        href={href}
        album={album}
        keepPlace={keepPlace}
        canDownload={canDownload}
      />
      <ImageViewer images={images} shown={image} onShow={show} href={href} canDownload={canDownload} />
      <TextViewer
        file={text}
        onClose={() => setText(undefined)}
        href={href}
        keepPlace={keepPlace}
        canDownload={canDownload}
      />
    </>
  );
  // Where the pictures were left, read when the page draws (the viewer
  // closing draws it), to open them there again.
  const kept = picturePlace(book);
  const place = kept === undefined ? -1 : book.indexOf(kept);
  return {
    open,
    viewers,
    playing: track,
    pictures: { place, left: kept, read: () => show(book[Math.max(place, 0)]) },
    playAll: () => play(tracks[0]),
    // The text to read, and whether it was left part way; named where there are several.
    novel: toRead && {
      left: readingPlace(href(toRead)) !== undefined,
      name: texts.length > 1 ? toRead.name : undefined,
      read: () => setText(toRead),
    },
  };
}

/** What opening a file does, for its button's name. */
export function openLabel(f: ResourceFile): string {
  return f.preview === 'audio' ? m.resource_play_file({ name: f.name }) : m.resource_view_file({ name: f.name });
}

/** A file's path in a list: a button that opens it when the page can show it. */
export function FileName({
  file,
  label,
  onOpen,
  className,
}: {
  file: ResourceFile;
  /** What to call it, when not its whole path: its name inside the folder shown. */
  label?: string;
  onOpen: (f: ResourceFile) => void;
  className?: string;
}) {
  const shown = label ?? <FilePath name={file.name} />;
  if (file.preview === 'none') {
    return <span className={className}>{shown}</span>;
  }
  return (
    <button
      type="button"
      onClick={() => onOpen(file)}
      aria-label={openLabel(file)}
      // On a touch screen nothing hovers: a soft underline says it opens, and
      // the target reaches above and below the line without moving it.
      className={cn(
        'cursor-pointer text-left underline-offset-4 hover:underline pointer-coarse:-my-2.5 pointer-coarse:py-2.5 pointer-coarse:underline pointer-coarse:decoration-border',
        className,
      )}
    >
      {shown}
    </button>
  );
}
