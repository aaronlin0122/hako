import { Pencil, Play } from 'lucide-react';
import { useState } from 'react';
import { $api } from '@/api/client';
import { BackLink } from '@/components/ui/back-link';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { pageFrame } from '@/components/ui/page';
import { useTitle } from '@/components/ui/use-title';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';
import { AlbumCover } from './AlbumCover';
import { AlbumDialog } from './AlbumDialog';
import { TrackList } from './TrackList';
import { playQueue } from './player';

/** An album: its picture and name, and its tracks as its folder holds them now. */
export function AlbumPage({ albumId }: { albumId: number }) {
  const { data: album } = $api.useSuspenseQuery('get', '/music/albums/{id}', { params: { path: { id: albumId } } });
  const [editing, setEditing] = useState(false);
  useTitle(album.title);
  return (
    <main id="main" className={cn(pageFrame, 'flex flex-col gap-6 pt-5 pb-10 md:pt-8')}>
      <BackLink to="/music">{m.nav_music()}</BackLink>
      <header className="flex flex-col gap-5 sm:flex-row sm:items-end">
        <AlbumCover album={album} className="w-40 shrink-0 shadow-card sm:w-52" />
        <div className="flex min-w-0 flex-col gap-2">
          <h1 className="text-[26px] leading-tight font-bold md:text-[32px]">{album.title}</h1>
          <p className="flex flex-wrap items-center gap-2 text-muted-foreground">
            {album.artist && <span>{album.artist}</span>}
            <span className="text-subtle-foreground">{m.music_track_count({ count: album.tracks.length })}</span>
            {album.r18 && <Badge variant="outline">{m.music_r18_badge()}</Badge>}
          </p>
          <div className="mt-2 flex flex-wrap gap-2">
            <Button disabled={album.tracks.length === 0} onClick={() => playQueue(album.tracks)}>
              <Play />
              {m.music_play_all()}
            </Button>
            {album.canEdit && (
              <Button variant="outline" onClick={() => setEditing(true)}>
                <Pencil />
                {m.music_edit_album()}
              </Button>
            )}
          </div>
          {album.folder && <p className="text-[13px] break-all text-subtle-foreground">{album.folder}</p>}
        </div>
      </header>
      {album.tracks.length === 0 ? (
        <p className="text-muted-foreground">{m.music_album_empty()}</p>
      ) : (
        <TrackList tracks={album.tracks} download={album.download} />
      )}
      {editing && <AlbumDialog album={album} onClose={() => setEditing(false)} />}
    </main>
  );
}
