import { MutationCache, QueryCache, QueryClient, QueryClientProvider, QueryObserver } from '@tanstack/react-query';
import { createRouter, RouterProvider } from '@tanstack/react-router';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { errorStatus } from './api/client';
import { meQuery, statusQuery } from './api/queries';
import { followTheme, showAccent } from './lib/theme';
import { RouteError } from './features/shell/RouteError';
import { routeTree } from './routeTree.gen';
import './styles.css';

/*
 * A 401 inside the logged-in area means the login ended there and then:
 * it ran out, or was signed out from another device. Go to the login page,
 * which comes back here afterwards, instead of failing the page.
 */
function onLoginLost(err: unknown) {
  if (errorStatus(err) !== 401) return;
  if (!router.state.matches.some((match) => match.routeId === '/_app')) return;
  queryClient.setQueryData(meQuery.queryKey, null);
  void router.navigate({ to: '/login', search: { redirect: router.state.location.href }, replace: true });
}

const queryClient = new QueryClient({
  queryCache: new QueryCache({ onError: onLoginLost }),
  mutationCache: new MutationCache({ onError: onLoginLost }),
  defaultOptions: {
    queries: {
      // A 4xx will not change by asking again.
      retry: (count, err) => (errorStatus(err) ?? 500) >= 500 && count < 2,
    },
  },
});

followTheme();
// The admin's accent, from the status every page reads, again whenever it changes.
new QueryObserver(queryClient, statusQuery).subscribe(({ data }) => {
  if (data) showAccent(data.accent);
});

const router = createRouter({
  routeTree,
  context: { queryClient },
  defaultPreload: 'intent',
  defaultPreloadStaleTime: 0,
  scrollRestoration: true,
  defaultErrorComponent: RouteError,
});

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}

const root = document.getElementById('root');
if (!root) throw new Error('#root is missing from index.html');
createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
);
