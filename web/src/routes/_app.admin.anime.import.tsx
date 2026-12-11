import { createFileRoute } from '@tanstack/react-router';
import { z } from 'zod';
import { ImportPage } from '@/features/admin/import/ImportPage';

export const Route = createFileRoute('/_app/admin/anime/import')({
  validateSearch: z.object({ source: z.string().optional() }),
  component: function Import() {
    const { source } = Route.useSearch();
    return <ImportPage key={source} source={source} />;
  },
});
