import { createFileRoute } from '@tanstack/react-router';
import { ImportPage } from '@/features/admin/import/ImportPage';

export const Route = createFileRoute('/_app/admin/import')({
  component: ImportPage,
});
