import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MantineProvider } from '@mantine/core';
import { Notifications } from '@mantine/notifications';
import { useEffect, useState } from 'react';
import { createBrowserRouter, RouterProvider } from 'react-router';

import { setUnauthorizedHandler } from '@/shared/api/client';
import { dropSession } from '@/shared/api/queries';

import { routes } from '@/app/router';
import { theme } from '@/app/theme';
import { ThemeColor } from '@/app/ThemeColor';
import { UpdateBanner } from '@/app/UpdateBanner';

function makeQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: 1,
        refetchOnWindowFocus: true,
      },
    },
  });
}

type Props = {
  /** Omitted in the app: the browser router. Tests pass a memory router. */
  router?: ReturnType<typeof createBrowserRouter>;
  /** Omitted in the app: one client is created and kept. Tests pass their own. */
  queryClient?: QueryClient;
};

export function App({ router, queryClient: given }: Props) {
  const [queryClient] = useState(given ?? makeQueryClient);

  // A request answered with 401 means the cookie is gone: forget the session,
  // the protected routes then redirect to the login page.
  useEffect(() => {
    setUnauthorizedHandler(() => dropSession(queryClient));
    return () => setUnauthorizedHandler(null);
  }, [queryClient]);

  return (
    <QueryClientProvider client={queryClient}>
      {/* The scheme follows the system until the profile chooses one for this browser. */}
      <MantineProvider theme={theme} defaultColorScheme="auto">
        <ThemeColor />
        <Notifications position="top-center" limit={3} />
        <UpdateBanner />
        <RouterProvider router={router ?? createBrowserRouter(routes)} />
      </MantineProvider>
    </QueryClientProvider>
  );
}
