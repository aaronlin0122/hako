import { createFileRoute } from '@tanstack/react-router';
import { searchOf, text } from '@/lib/route-params';
import { MangaImportPage } from '@/features/admin/manga/MangaImportPage';

export const Route = createFileRoute('/_app/admin/manga/import')({
  // A friend's manga upload comes with its title, to search for.
  validateSearch: searchOf({ source: text, title: text }),
  component: function Import() {
    const { source, title } = Route.useSearch();
    return <MangaImportPage key={source} source={source} title={title} />;
  },
});
