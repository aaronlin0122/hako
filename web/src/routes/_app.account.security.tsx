import { createFileRoute } from '@tanstack/react-router';
import { SecurityPage } from '@/features/account/SecurityPage';
import { passkeysQuery, twoFactorQuery } from '@/features/account/queries';

export const Route = createFileRoute('/_app/account/security')({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData(passkeysQuery),
      context.queryClient.ensureQueryData(twoFactorQuery),
    ]),
  component: SecurityPage,
});
