import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createRouter, RouterProvider } from '@tanstack/react-router';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { errorStatus, isProblemCode } from './api/client';
import { meQuery } from './api/queries';
import { rememberPages } from './lib/leave';
import { followTheme } from './lib/theme';
import { RouteError } from './features/shell/RouteError';
import { routeTree } from './routeTree.gen';
import './styles.css';

/*
 * not_authenticated inside the logged-in area means the login ended there
 * and then: it ran out, or was signed out from another device. Go to the
 * login page, which comes back here afterwards, instead of failing the
 * page. Other 401s (a wrong password, a passkey that failed) leave the
 * login as it was.
 */
function onLoginLost(err: unknown) {
  if (!isProblemCode(err, 'not_authenticated')) return;
  if (!router.state.matches.some((match) => match.routeId === '/_app')) return;
  queryClient.setQueryData(meQuery.queryKey, null);
  void router.navigate({ to: '/login', search: { redirect: router.state.location.href }, replace: true });
}

/*
 * The admin may change what a friend may do while their page is open. Ask
 * again who is logged in when the server refuses something and when the page
 * comes back into view, and load the routes again when the answer changed:
 * they read the user once, as they load.
 */
async function recheckUser() {
  if (!router.state.matches.some((match) => match.routeId === '/_app')) return;
  const before = queryClient.getQueryData(meQuery.queryKey);
  await queryClient.refetchQueries({ queryKey: meQuery.queryKey });
  // Unchanged data keeps the same object.
  if (queryClient.getQueryData(meQuery.queryKey) !== before) void router.invalidate();
}

document.addEventListener('visibilitychange', () => {
  const at = queryClient.getQueryState(meQuery.queryKey)?.dataUpdatedAt ?? 0;
  if (document.visibilityState === 'visible' && Date.now() - at > 60_000) void recheckUser();
});

function onError(err: unknown) {
  if (errorStatus(err) === 403) void recheckUser();
  else onLoginLost(err);
}

const queryClient = new QueryClient({
  queryCache: new QueryCache({ onError }),
  mutationCache: new MutationCache({ onError }),
  defaultOptions: {
    queries: {
      // A 4xx will not change by asking again.
      retry: (count, err) => (errorStatus(err) ?? 500) >= 500 && count < 2,
    },
  },
});

followTheme();

const router = createRouter({
  routeTree,
  context: { queryClient },
  defaultPreload: 'intent',
  defaultPreloadStaleTime: 0,
  scrollRestoration: true,
  defaultErrorComponent: RouteError,
});
rememberPages(router);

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
