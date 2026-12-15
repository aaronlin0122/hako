import { createFileRoute } from '@tanstack/react-router';
import { flag, searchOf, text } from '@/lib/route-params';
import { MangaImportPage } from '@/features/admin/manga/MangaImportPage';

export const Route = createFileRoute('/_app/admin/manga/import')({
  // A friend's manga upload comes with its title, to search for, and whether they marked it R18.
  validateSearch: searchOf({ source: text, here: text, title: text, r18: flag }),
  component: function Import() {
    const { source, here, title, r18 } = Route.useSearch();
    return <MangaImportPage key={here ?? source} source={source} here={here} title={title} r18={r18} />;
  },
});
