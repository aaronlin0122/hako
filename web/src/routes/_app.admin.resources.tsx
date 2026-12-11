import { createFileRoute } from '@tanstack/react-router';
import * as z from 'zod/mini';
import { ResourceImportPage } from '@/features/admin/ResourceImportPage';

export const Route = createFileRoute('/_app/admin/resources')({
  validateSearch: z.object({
    source: z.optional(z.string()),
    category: z.optional(z.enum(['software', 'book', 'music', 'other'])),
  }),
  component: function Import() {
    const { source, category } = Route.useSearch();
    return <ResourceImportPage key={source} source={source} category={category} />;
  },
});
