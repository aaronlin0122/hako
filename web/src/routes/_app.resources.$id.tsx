import { createFileRoute } from '@tanstack/react-router';
import { useEffect } from 'react';
import { $api } from '@/api/client';
import { idParam, searchOf, wholeNumber } from '@/lib/route-params';
import { ResourcePage } from '@/features/resources/ResourcePage';

// ?read=12 opens the resource's text file 12 where reading stopped.
const validateSearch = searchOf({ read: wholeNumber(1) });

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
      if (read !== undefined) void navigate({ search: { read: undefined }, replace: true });
    }, [read, navigate]);
    // A page per resource: going from one to another starts its state afresh.
    return <ResourcePage key={id} id={id} user={user} reading={read} />;
  },
});
