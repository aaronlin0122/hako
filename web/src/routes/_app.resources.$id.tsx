import { createFileRoute } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { idParam } from '@/lib/route-params';
import { ResourcePage } from '@/features/resources/ResourcePage';

export const Route = createFileRoute('/_app/resources/$id')({
  params: { parse: (p) => ({ id: idParam(p.id) }), stringify: (p) => ({ id: String(p.id) }) },
  loader: ({ context, params }) =>
    context.queryClient.ensureQueryData(
      $api.queryOptions('get', '/resources/{id}', { params: { path: { id: params.id } } }),
    ),
  component: function Resource() {
    const { id } = Route.useParams();
    const { user } = Route.useRouteContext();
    return <ResourcePage id={id} user={user} />;
  },
});
