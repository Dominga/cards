import i18next from 'i18next';
import { useEffect } from 'react';
import { Navigate, Outlet, useLocation } from 'react-router';

import { changeLocale, isLocale } from '@/app/i18n';
import { useSession } from '@/shared/api/queries';
import { ErrorState } from '@/shared/components/ErrorState';
import { readStoredLocale } from '@/shared/lib/storage';

import { FrameSkeleton } from './AppShell';

/** Lets a signed-in user through and sends everybody else to the login page. */
export function RequireAuth() {
  const { user, meta, isPending, refetch } = useSession();
  const location = useLocation();

  // The first visit follows the language stored with the account; a language
  // chosen on this device before wins.
  useEffect(() => {
    if (user && isLocale(user.locale) && readStoredLocale() === null && i18next.language !== user.locale) {
      void changeLocale(user.locale);
    }
  }, [user]);

  // The frame already stands, and the page with it, until it is known who is asking.
  if (isPending) return <FrameSkeleton />;
  if (!meta) {
    return <ErrorState onRetry={() => void refetch()} />;
  }
  if (meta.setup_required) {
    return <Navigate to="/setup" replace />;
  }
  if (!user) {
    return <Navigate to="/login" replace state={{ from: location.pathname + location.search }} />;
  }
  return <Outlet />;
}

/** Lets only administrators through. */
export function AdminRoute() {
  const { user } = useSession();
  if (!user?.is_admin) {
    return <Navigate to="/" replace />;
  }
  return <Outlet />;
}
