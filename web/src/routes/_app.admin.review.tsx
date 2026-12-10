import { createFileRoute } from '@tanstack/react-router';
import { reviewsQuery } from '@/api/queries';
import { ReviewPage } from '@/features/admin/ReviewPage';

export const Route = createFileRoute('/_app/admin/review')({
  loader: ({ context }) => context.queryClient.ensureQueryData(reviewsQuery),
  component: ReviewPage,
});
