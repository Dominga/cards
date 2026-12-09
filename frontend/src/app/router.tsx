import { createMemoryRouter, Navigate, type RouteObject } from 'react-router';

import { AdminRoute, RequireAuth } from '@/app/RequireAuth';
import { AppShell } from '@/app/AppShell';
import { UsersPage } from '@/features/admin/UsersPage';
import { LoginPage } from '@/features/auth/LoginPage';
import { SetupPage } from '@/features/auth/SetupPage';
import { HomePage } from '@/features/home/HomePage';
import { NotFoundPage } from '@/features/home/NotFoundPage';
import { ProfilePage } from '@/features/profile/ProfilePage';

export const routes: RouteObject[] = [
  { path: '/login', element: <LoginPage /> },
  { path: '/setup', element: <SetupPage /> },
  {
    path: '/',
    element: <RequireAuth />,
    children: [
      {
        element: <AppShell />,
        children: [
          { index: true, element: <HomePage /> },
          { path: 'profile', element: <ProfilePage /> },
          {
            path: 'admin',
            element: <AdminRoute />,
            children: [
              { index: true, element: <Navigate to="/admin/users" replace /> },
              { path: 'users', element: <UsersPage /> },
            ],
          },
        ],
      },
    ],
  },
  { path: '*', element: <NotFoundPage /> },
];

/** A router over the app routes that leaves the address bar alone; for tests. */
export function createTestRouter(initialUrl = '/') {
  return createMemoryRouter(routes, { initialEntries: [initialUrl] });
}
