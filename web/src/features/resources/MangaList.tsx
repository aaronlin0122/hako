import { $api, type MangaShelfItem } from '@/api/client';
import { SeriesTile } from '@/features/manga/SeriesTile';
import type { ResourceSort } from './ResourcesPage';

/** Every series, for those who may read manga: undefined until it loads. */
export function useMangaSeries(enabled: boolean): MangaShelfItem[] | undefined {
  const home = $api.useQuery('get', '/manga/home', {}, { enabled });
  return home.data?.series;
}

/** The series whose title or authors hold q, in sort's order. */
export function findSeries(series: MangaShelfItem[], q: string, sort: ResourceSort): MangaShelfItem[] {
  const query = q.trim().toLowerCase();
  const found = query
    ? series.filter((s) => s.title.toLowerCase().includes(query) || s.authors.toLowerCase().includes(query))
    : series;
  // Newest first as the shelf comes; nothing counts how often a series is saved.
  return sort === 'title' ? found.toSorted((a, b) => a.title.localeCompare(b.title)) : found;
}

/** The manga among everything else, as covers. */
export function MangaGrid({ series }: { series: MangaShelfItem[] }) {
  return (
    <ul className="grid grid-cols-3 gap-x-3 gap-y-6 sm:grid-cols-[repeat(auto-fill,minmax(160px,1fr))] sm:gap-x-5">
      {series.map((s) => (
        <li key={s.id}>
          <SeriesTile series={s} />
        </li>
      ))}
    </ul>
  );
}
