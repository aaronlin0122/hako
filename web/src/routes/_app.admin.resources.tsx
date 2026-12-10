import { createFileRoute } from '@tanstack/react-router';
import { ResourceImportPage } from '@/features/admin/ResourceImportPage';

export const Route = createFileRoute('/_app/admin/resources')({
  component: ResourceImportPage,
});
