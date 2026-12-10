import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { browserZone } from '@/shared/lib/zone';

import { del, get, patch, post, setCsrfToken } from './client';
import type { Meta, Preferences, PublicUser, SessionResponse, SetupStatus, UserChanges, UserList } from './types';

// Queries poll in the background so that changes made on another device appear by themselves.
const POLL = 30_000;

export const metaOptions = {
  queryKey: ['meta'],
  queryFn: async () => {
    const meta = await get<Meta>('/meta');
    // The client keeps nothing of the session between page loads: the CSRF token
    // comes back with every answer about the signed-in user.
    setCsrfToken(meta.csrf ?? null);
    return meta;
  },
  staleTime: 10_000,
  refetchInterval: 2 * POLL,
  retry: false,
} as const;

export const usersOptions = {
  queryKey: ['users'],
  queryFn: () => get<UserList>('/users'),
  staleTime: 10_000,
  refetchInterval: POLL,
} as const;

// The shape of the meta cache before the server answered.
const blankMeta: Meta = {
  app: 'cards',
  version: '',
  user: null,
  setup_required: false,
  max_attachment_bytes: 0,
  allday_reminder: '09:00',
};

export function useMeta() {
  return useQuery(metaOptions);
}

export function useUsers() {
  return useQuery(usersOptions);
}

/** The signed-in user (or null) and the state of the meta request. */
export function useSession() {
  const meta = useMeta();
  return {
    user: meta.data?.user ?? null,
    meta: meta.data,
    isPending: meta.isPending,
    isError: meta.isError,
    refetch: meta.refetch,
  };
}

/** The zone the app shows time in: the one of the account, and the clock of the browser while the account has none. */
export function useZone(): string {
  const { user } = useSession();
  return user?.time_zone || browserZone();
}

/** Whether the first admin still has to be created. */
export function useSetupStatus() {
  return useQuery({
    queryKey: ['setup-status'],
    queryFn: () => get<SetupStatus>('/setup'),
    staleTime: 0,
    retry: false,
  });
}

/** Stores the session an answer carries: the CSRF token, and the user in the meta cache. */
export function applySession(queryClient: ReturnType<typeof useQueryClient>, session: SessionResponse): void {
  setCsrfToken(session.csrf);
  queryClient.setQueryData<Meta>(['meta'], (old) => ({
    ...(old ?? blankMeta),
    user: session.user,
    csrf: session.csrf,
    setup_required: false,
  }));
}

/** Forgets the session after a logout or an expired cookie. */
export function dropSession(queryClient: ReturnType<typeof useQueryClient>): void {
  setCsrfToken(null);
  queryClient.setQueryData<Meta>(['meta'], (old) => ({ ...(old ?? blankMeta), user: null, csrf: undefined }));
}

export function useLogin() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (credentials: { username: string; password: string }) =>
      post<SessionResponse>('/auth/login', credentials),
    onSuccess: (session) => applySession(queryClient, session),
  });
}

// The session is not dropped on the client: signing out leaves the page (see
// `leaveFor`), and the next page load asks the server what is true. Dropping it
// here would send the protected pages to the login page on their own, and that
// redirect remembers the address for the next sign-in.
export function useLogout() {
  return useMutation({ mutationFn: () => post<void>('/auth/logout') });
}

export function usePreferences() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (changes: Preferences) => patch<PublicUser>('/auth/preferences', changes),
    onSuccess: (user) => {
      queryClient.setQueryData<Meta>(['meta'], (old) => (old ? { ...old, user } : old));
      queryClient.invalidateQueries({ queryKey: ['users'] });
    },
  });
}

export function useChangePassword() {
  return useMutation({
    mutationFn: (input: { current_password: string; new_password: string }) =>
      post<void>('/auth/password', input),
  });
}

export function useCreateUser() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (changes: UserChanges & { username: string; password: string }) =>
      post<PublicUser>('/users', changes),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['users'] }),
  });
}

export function useUpdateUser() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, changes }: { id: number; changes: UserChanges }) =>
      patch<PublicUser>(`/users/${id}`, changes),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['users'] });
      // The user may have changed their own account.
      queryClient.invalidateQueries({ queryKey: ['meta'] });
    },
  });
}

export function useDeleteUser() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => del<void>(`/users/${id}`),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['users'] }),
  });
}
