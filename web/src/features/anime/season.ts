import { m } from '@/paraglide/messages';

const seasons = [m.anime_season_winter, m.anime_season_spring, m.anime_season_summer, m.anime_season_autumn];

/** Names a broadcast season given by its first month ("2023-10"); "" is an unknown date. */
export function seasonLabel(key: string): string {
  const [year, month] = key.split('-').map(Number);
  const season = year && month ? seasons[Math.floor((month - 1) / 3)] : undefined;
  return season ? season({ year: String(year) }) : m.anime_season_other();
}
