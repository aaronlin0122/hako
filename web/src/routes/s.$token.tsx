import { createFileRoute, redirect } from '@tanstack/react-router';
import { SharePage } from '@/features/shares/SharePage';

export const Route = createFileRoute('/s/$token')({
  // A link pasted with what followed it in a message (「。」, a bracket):
  // the token is what comes before.
  beforeLoad: ({ params }) => {
    const token = /^[\w-]+/.exec(params.token)?.[0];
    if (token && token !== params.token) throw redirect({ to: '/s/$token', params: { token }, replace: true });
  },
  component: function Share() {
    const { token } = Route.useParams();
    return <SharePage token={token} />;
  },
});
