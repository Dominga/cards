import { createMemoryRouter, type RouteObject } from 'react-router';

import { AppShell } from '@/app/AppShell';
import { HomePage } from '@/features/home/HomePage';
import { NotFoundPage } from '@/features/home/NotFoundPage';

export const routes: RouteObject[] = [
  {
    path: '/',
    element: <AppShell />,
    children: [{ index: true, element: <HomePage /> }],
  },
  { path: '*', element: <NotFoundPage /> },
];

/** A router over the app routes that leaves the address bar alone; for tests. */
export function createTestRouter(initialUrl = '/') {
  return createMemoryRouter(routes, { initialEntries: [initialUrl] });
}
