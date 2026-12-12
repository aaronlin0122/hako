import { $api, type ShelfWork } from '@/api/client';
import { WorkTile } from '@/features/anime/WorkTile';
import type { ResourceSort } from './ResourcesPage';

/** Every work with a file, for those who may watch anime: undefined until it loads. */
export function useAnimeWorks(enabled: boolean): ShelfWork[] | undefined {
  const home = $api.useQuery('get', '/anime/home', {}, { enabled });
  return home.data?.shelves.flatMap((s) => s.works);
}

/** The works whose title holds q, in sort's order. */
export function findWorks(works: ShelfWork[], q: string, sort: ResourceSort): ShelfWork[] {
  const query = q.trim().toLowerCase();
  const found = query ? works.filter((w) => w.title.toLowerCase().includes(query)) : works;
  // Newest first as the shelves come; nothing counts how often a work is saved.
  return sort === 'title' ? found.toSorted((a, b) => a.title.localeCompare(b.title)) : found;
}

/** The anime among everything else, as posters. */
export function AnimeGrid({ works }: { works: ShelfWork[] }) {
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
