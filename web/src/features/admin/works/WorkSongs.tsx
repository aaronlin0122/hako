import { $api, type AdminWork, type EpisodeSongs } from '@/api/client';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { Facts } from '@/components/ui/facts';
import { formatClock, formatEpisode } from '@/lib/format';
import { m } from '@/paraglide/messages';

type Song = EpisodeSongs['opening'];

const fromLabel: Record<Song['from'], () => string> = {
  chapter: m.works_song_from_chapter,
  ear: m.works_song_from_ear,
  none: m.works_song_none,
  waiting: m.works_song_waiting,
  later: m.works_song_later,
  unreadable: m.works_song_unreadable,
  missing: m.works_song_missing,
  no_ffmpeg: m.works_song_no_ffmpeg,
};

/** How many of a work's episodes have an opening and an ending the player offers to skip, and where each came from. */
export function WorkSongs({ work: w }: { work: AdminWork }) {
  // Looked at again while an analysis is to come, so the list follows it.
  const { data } = $api.useQuery(
    'get',
    '/admin/anime/works/{id}/songs',
    { params: { path: { id: w.id } } },
    {
      refetchInterval: (q) =>
        q.state.data?.some((e) => e.opening.from === 'waiting' || e.ending.from === 'waiting') ? 5000 : false,
    },
  );
  if (!data || data.length === 0) return null;
  const openings = data.filter((e) => e.opening.span).length;
  const endings = data.filter((e) => e.ending.span).length;
  const waiting = data.filter((e) => e.opening.from === 'waiting' || e.ending.from === 'waiting').length;
  return (
    <section className="flex flex-col gap-1.5">
      <h3 className="font-medium">{m.works_songs_title()}</h3>
      <p className="text-[13px] text-subtle-foreground">
        {m.works_songs_summary({ count: data.length, openings, endings })}
        {waiting > 0 && m.works_songs_waiting({ count: waiting })}
      </p>
      <Collapsible className="text-[13px] text-subtle-foreground">
        <CollapsibleTrigger>{m.works_songs_list()}</CollapsibleTrigger>
        <CollapsibleContent>
          <p className="py-1.5">{m.works_songs_hint()}</p>
          <ul className="flex max-h-72 flex-col overflow-y-auto">
            {data.map((e) => (
              <li key={e.id} className="flex gap-3 border-b border-border-soft py-1.5 last:border-b-0">
                <span className="w-16 shrink-0 font-medium text-foreground">{formatEpisode(e.number)}</span>
                <span className="flex min-w-0 flex-col">
                  <SongLine label={m.works_song_opening()} song={e.opening} />
                  <SongLine label={m.works_song_ending()} song={e.ending} />
                </span>
              </li>
            ))}
          </ul>
        </CollapsibleContent>
      </Collapsible>
    </section>
  );
}

function SongLine({ label, song }: { label: string; song: Song }) {
  return (
    <span>
      <Facts
        items={[
          label,
          song.span && `${formatClock(song.span.start)}–${formatClock(song.span.end)}`,
          fromLabel[song.from](),
          song.span && !song.span.auto && m.works_song_ask(),
        ]}
      />
    </span>
  );
}
