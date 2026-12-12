import { createFileRoute } from '@tanstack/react-router';
import { oneOf, searchOf, text } from '@/lib/route-params';
import { ResourceImportPage } from '@/features/admin/ResourceImportPage';

export const Route = createFileRoute('/_app/admin/resources')({
  validateSearch: searchOf({
    source: text,
    category: oneOf('software', 'book', 'music', 'other'),
  }),
  component: function Import() {
    const { source, category } = Route.useSearch();
    return <ResourceImportPage key={source} source={source} category={category} />;
  },
});
