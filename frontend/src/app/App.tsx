import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MantineProvider } from '@mantine/core';
import { Notifications } from '@mantine/notifications';
import { createBrowserRouter, RouterProvider } from 'react-router';

import { routes } from '@/app/router';
import { theme } from '@/app/theme';
import { UpdateBanner } from '@/app/UpdateBanner';

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: 1,
      refetchOnWindowFocus: true,
      staleTime: 10_000,
    },
  },
});

// `router` is normally omitted (the browser router); tests pass a memory router.
export function App({ router }: { router?: ReturnType<typeof createBrowserRouter> }) {
  return (
    <QueryClientProvider client={queryClient}>
      <MantineProvider theme={theme} defaultColorScheme="light">
        <Notifications position="top-center" limit={3} />
        <UpdateBanner />
        <RouterProvider router={router ?? createBrowserRouter(routes)} />
      </MantineProvider>
    </QueryClientProvider>
  );
}
