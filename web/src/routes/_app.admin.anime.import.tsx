import { createFileRoute } from '@tanstack/react-router';
import { searchOf, text } from '@/lib/route-params';
import { ImportPage } from '@/features/admin/import/ImportPage';

export const Route = createFileRoute('/_app/admin/anime/import')({
  validateSearch: searchOf({ source: text, here: text }),
  component: function Import() {
    const { source, here } = Route.useSearch();
    return <ImportPage key={here ?? source} source={source} here={here} />;
  },
});
