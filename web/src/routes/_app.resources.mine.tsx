import { createFileRoute } from '@tanstack/react-router';
import { myResourcesQuery } from '@/api/queries';
import { MinePage } from '@/features/resources/MinePage';

export const Route = createFileRoute('/_app/resources/mine')({
  loader: ({ context }) => context.queryClient.ensureQueryData(myResourcesQuery),
  component: MinePage,
});
