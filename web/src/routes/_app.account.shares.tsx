import { createFileRoute } from '@tanstack/react-router';
import { MyShares } from '@/features/account/MyShares';
import { mySharesQuery } from '@/features/account/queries';

export const Route = createFileRoute('/_app/account/shares')({
  loader: ({ context }) => context.queryClient.ensureQueryData(mySharesQuery),
  component: MyShares,
});
