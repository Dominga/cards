import { createMemoryRouter, Navigate, type RouteObject } from 'react-router';

import { AdminRoute, RequireAuth } from '@/app/RequireAuth';
import { AppShell } from '@/app/AppShell';
import { RouteError } from '@/app/RouteError';
import { UsersPage } from '@/features/admin/UsersPage';
import { LoginPage } from '@/features/auth/LoginPage';
import { SetupPage } from '@/features/auth/SetupPage';
import { HomePage } from '@/features/boards/HomePage';
import { BoardPage } from '@/features/board/BoardPage';
import { CalendarPage } from '@/features/calendar/CalendarPage';
import { NotFoundPage } from '@/features/home/NotFoundPage';
import { ProfilePage } from '@/features/profile/ProfilePage';

export const routes: RouteObject[] = [
  { path: '/login', element: <LoginPage />, errorElement: <RouteError /> },
  { path: '/setup', element: <SetupPage />, errorElement: <RouteError /> },
  {
    path: '/',
    element: <RequireAuth />,
    errorElement: <RouteError />,
    children: [
      {
        element: <AppShell />,
        children: [
          { index: true, element: <HomePage /> },
          { path: 'boards/:id', element: <BoardPage /> },
          { path: 'calendar', element: <CalendarPage /> },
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
  { path: '*', element: <NotFoundPage />, errorElement: <RouteError /> },
];

/** A router over the app routes that leaves the address bar alone; for tests. */
export function createTestRouter(initialUrl = '/') {
  return createMemoryRouter(routes, { initialEntries: [initialUrl] });
}
