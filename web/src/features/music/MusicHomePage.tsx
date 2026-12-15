import { useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { ListMusic, Plus } from 'lucide-react';
import { useState } from 'react';
import { $api, api, type User } from '@/api/client';
import { invalidatePaths } from '@/api/queries';
import { Button } from '@/components/ui/button';
import { pageFrame } from '@/components/ui/page';
import { useTitle } from '@/components/ui/use-title';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';
import { AlbumCover } from './AlbumCover';
import { PlaylistNameDialog } from './PlaylistNameDialog';

/** The listener's playlists, then every album, the latest added first. */
export function MusicHomePage({ user }: { user: User }) {
  const { data: albums } = $api.useSuspenseQuery('get', '/music/albums');
  const { data: playlists } = $api.useSuspenseQuery('get', '/music/playlists');
  const [naming, setNaming] = useState(false);
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  useTitle(m.nav_music());

  return (
    <main id="main" className={cn(pageFrame, 'flex flex-col gap-10 pt-5 pb-10 md:pt-8')}>
      <h1 className="sr-only">{m.nav_music()}</h1>
      <section className="flex flex-col gap-3">
        <div className="flex items-center justify-between gap-3">
          <h2 className="text-lg font-semibold">{m.music_playlists()}</h2>
          <Button variant="outline" size="sm" onClick={() => setNaming(true)}>
            <Plus />
            {m.music_new_playlist()}
          </Button>
        </div>
        {playlists.length === 0 ? (
          <p className="text-[14px] text-subtle-foreground">{m.music_playlists_empty()}</p>
        ) : (
          <ul className="grid grid-cols-[repeat(auto-fill,minmax(200px,1fr))] gap-2">
            {playlists.map((p) => (
              <li key={p.id}>
                <Link
                  to="/music/playlists/$playlistId"
                  params={{ playlistId: p.id }}
                  className="flex min-h-14 items-center gap-3 rounded-xl border border-border-soft bg-card px-3 hover:bg-accent"
                >
                  <ListMusic size={20} className="shrink-0 text-subtle-foreground" aria-hidden />
                  <span className="flex min-w-0 flex-col">
                    <span className="truncate font-medium">{p.name}</span>
                    <span className="text-[12px] text-subtle-foreground">
                      {m.music_track_count({ count: p.trackCount })}
                    </span>
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </section>
      <section className="flex flex-col gap-4">
        <div className="flex items-baseline gap-3">
          <h2 className="text-lg font-semibold">{m.music_albums()}</h2>
          {albums.length > 0 && (
            <span className="text-[13px] text-subtle-foreground">{m.music_album_count({ count: albums.length })}</span>
          )}
        </div>
        {albums.length === 0 ? (
          <p className="max-w-[560px] leading-relaxed text-muted-foreground">
            {user.role === 'admin' ? m.music_empty_admin() : m.music_empty_friend()}
          </p>
        ) : (
          <ul className="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-x-5 gap-y-7">
            {albums.map((a) => (
              <li key={a.id}>
                <Link
                  to="/music/$albumId"
                  params={{ albumId: a.id }}
                  className="group flex min-w-0 flex-col gap-2.5 outline-none"
                >
                  <AlbumCover
                    album={a}
                    className="shadow-card ring-primary transition duration-200 group-hover:-translate-y-1 group-hover:shadow-lift group-focus-visible:ring-2"
                  />
                  <span className="flex flex-col gap-0.5 px-0.5">
                    <span className="line-clamp-2 text-[14px] leading-snug font-semibold">{a.title}</span>
                    <span className="line-clamp-1 text-[12px] text-subtle-foreground">
                      {[a.artist, m.music_track_count({ count: a.trackCount })]
                        .filter(Boolean)
                        .join(m.common_title_separator())}
                    </span>
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </section>
      {naming && (
        <PlaylistNameDialog
          title={m.music_new_playlist()}
          initial=""
          onClose={() => setNaming(false)}
          run={async (name) => {
            const made = await api.POST('/music/playlists', { body: { name } });
            if (made.data) await navigate({ to: '/music/playlists/$playlistId', params: { playlistId: made.data.id } });
            return made;
          }}
          onDone={() => invalidatePaths(queryClient, '/music/playlists')}
        />
      )}
    </main>
  );
}
