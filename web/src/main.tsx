import { QueryClient, QueryClientProvider, QueryObserver } from '@tanstack/react-query';
import { createRouter, RouterProvider } from '@tanstack/react-router';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { errorStatus } from './api/client';
import { statusQuery } from './api/queries';
import { followTheme, showAccent } from './lib/theme';
import { RouteError } from './features/shell/RouteError';
import { routeTree } from './routeTree.gen';
import './styles.css';

const queryClient = new QueryClient({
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
