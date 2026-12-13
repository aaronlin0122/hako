import { createFileRoute } from '@tanstack/react-router';
import { DevicesSection } from '@/features/account/DevicesSection';
import { devicesQuery } from '@/features/account/queries';

export const Route = createFileRoute('/_app/account/devices')({
  loader: ({ context }) => context.queryClient.ensureQueryData(devicesQuery),
  component: DevicesSection,
});
