import { $api } from '@/api/client';
import { WorkTile } from '@/features/anime/WorkTile';
import { m } from '@/paraglide/messages';
import type { ResourceSort } from './ResourcesPage';

/** The anime among everything else: every work with a file, those whose title holds q. */
export function AnimeList({ q, sort }: { q: string; sort: ResourceSort }) {
  const home = $api.useQuery('get', '/anime/home');
  if (!home.data) return null;
  const query = q.trim().toLowerCase();
  const all = home.data.shelves.flatMap((s) => s.works);
  const found = query ? all.filter((w) => w.title.toLowerCase().includes(query)) : all;
  // Newest first as the shelves come; nothing counts how often a work is saved.
  const works = sort === 'title' ? found.toSorted((a, b) => a.title.localeCompare(b.title)) : found;
  if (works.length === 0) {
    return (
      <p className="py-16 text-center text-subtle-foreground">
        {query ? m.resources_not_found({ query: q.trim() }) : m.resources_anime_empty()}
      </p>
    );
  }
  return (
    <ul className="grid grid-cols-3 gap-x-3 gap-y-6 sm:grid-cols-[repeat(auto-fill,minmax(160px,1fr))] sm:gap-x-5">
      {works.map((w) => (
        <li key={w.id}>
          <WorkTile work={w} />
        </li>
      ))}
    </ul>
  );
}
