import { createFileRoute } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { ReviewPage } from '@/features/admin/ReviewPage';

export const Route = createFileRoute('/_app/admin/review')({
  loader: ({ context }) => context.queryClient.ensureQueryData($api.queryOptions('get', '/admin/reviews')),
  component: ReviewPage,
});
