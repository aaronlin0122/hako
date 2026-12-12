import { createFileRoute } from '@tanstack/react-router';
import { searchOf, text } from '@/lib/route-params';
import { MangaImportPage } from '@/features/admin/manga/MangaImportPage';

export const Route = createFileRoute('/_app/admin/manga/import')({
  validateSearch: searchOf({ source: text }),
  component: function Import() {
    const { source } = Route.useSearch();
    return <MangaImportPage key={source} source={source} />;
  },
});
