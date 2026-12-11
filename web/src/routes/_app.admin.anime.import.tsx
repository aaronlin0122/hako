import { createFileRoute } from '@tanstack/react-router';
import * as z from 'zod/mini';
import { ImportPage } from '@/features/admin/import/ImportPage';

export const Route = createFileRoute('/_app/admin/anime/import')({
  validateSearch: z.object({ source: z.optional(z.string()) }),
  component: function Import() {
    const { source } = Route.useSearch();
    return <ImportPage key={source} source={source} />;
  },
});
