import { createFileRoute } from '@tanstack/react-router';
import { z } from 'zod';
import { ResourceImportPage } from '@/features/admin/ResourceImportPage';

export const Route = createFileRoute('/_app/admin/resources')({
  validateSearch: z.object({
    source: z.string().optional(),
    category: z.enum(['software', 'book', 'music', 'other']).optional(),
  }),
  component: function Import() {
    const { source, category } = Route.useSearch();
    return <ResourceImportPage key={source} source={source} category={category} />;
  },
});
