import { createFileRoute } from '@tanstack/react-router';
import { useEffect } from 'react';
import { $api } from '@/api/client';
import { idParam, oneOf, searchOf } from '@/lib/route-params';
import { ResourcePage } from '@/features/resources/ResourcePage';

// ?read=novel opens the resource's novel where reading stopped.
const validateSearch = searchOf({ read: oneOf('novel') });

export const Route = createFileRoute('/_app/resources/$id')({
  params: { parse: (p) => ({ id: idParam(p.id) }), stringify: (p) => ({ id: String(p.id) }) },
  validateSearch,
  loader: ({ context, params }) =>
    context.queryClient.ensureQueryData(
      $api.queryOptions('get', '/resources/{id}', { params: { path: { id: params.id } } }),
    ),
  component: function Resource() {
    const { id } = Route.useParams();
    const { read } = Route.useSearch();
    const { user } = Route.useRouteContext();
    const navigate = Route.useNavigate();
    // Asked once: back or a reload shows the page, not the book again.
    useEffect(() => {
      if (read) void navigate({ search: { read: undefined }, replace: true });
    }, [read, navigate]);
    // A page per resource: going from one to another starts its state afresh.
    return <ResourcePage key={id} id={id} user={user} reading={read === 'novel'} />;
  },
});
