import { QueryClient } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { App } from './App';
import { createTestRouter } from './router';
import { setCsrfToken } from '@/shared/api/client';
import type { Meta, PublicUser } from '@/shared/api/types';
import { leaveFor } from '@/shared/lib/navigation';

// The test must stay in the page it renders.
vi.mock('@/shared/lib/navigation', () => ({ leaveFor: vi.fn() }));

afterEach(() => {
  vi.unstubAllGlobals();
  vi.mocked(leaveFor).mockClear();
});

const admin: PublicUser = {
  id: 1,
  username: 'admin',
  display_name: 'Alex',
  is_admin: true,
  locale: 'ru',
  time_zone: '',
  reminders_scope: 'all',
  disabled: false,
};

const member: PublicUser = { ...admin, id: 2, username: 'masha', display_name: 'Masha', is_admin: false };

function metaWith(user: PublicUser | null, setupRequired = false): Meta {
  return {
    app: 'cards',
    version: 'test',
    user,
    csrf: user ? 'csrf-token' : undefined,
    setup_required: setupRequired,
    max_attachment_bytes: 26_214_400,
    allday_reminder: '09:00',
  };
}

/** Renders the app at a URL, with the server's meta already known. */
function renderAt(url: string, meta: Meta) {
  const queryClient = new QueryClient();
  queryClient.setQueryData(['meta'], meta);
  setCsrfToken(meta.csrf ?? null);
  return render(<App router={createTestRouter(url)} queryClient={queryClient} />);
}

describe('routing by session', () => {
  it('shows the boards page to a signed-in user', async () => {
    renderAt('/', metaWith(admin));

    expect(await screen.findByRole('heading', { name: 'Доски' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Профиль' })).toHaveAttribute('href', '/profile');
    expect(screen.getByRole('link', { name: 'Пользователи' })).toHaveAttribute('href', '/admin/users');
  });

  it('sends a signed-out visitor to the login page', async () => {
    renderAt('/', metaWith(null));

    expect(await screen.findByRole('heading', { name: 'Вход' })).toBeInTheDocument();
  });

  it('sends to the setup page while there is no admin', async () => {
    renderAt('/', metaWith(null, true));

    expect(await screen.findByRole('heading', { name: 'Первый запуск' })).toBeInTheDocument();
  });

  it('keeps a plain user away from the user administration', async () => {
    renderAt('/admin/users', metaWith(member));

    expect(await screen.findByRole('heading', { name: 'Доски' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Пользователи' })).not.toBeInTheDocument();
  });

  it('opens the user administration for an admin', async () => {
    renderAt('/admin/users', metaWith(admin));

    expect(await screen.findByRole('heading', { name: 'Пользователи' })).toBeInTheDocument();
  });

  it('shows the not-found page for unknown addresses', async () => {
    renderAt('/nowhere', metaWith(null));

    expect(await screen.findByRole('heading', { name: '404' })).toBeInTheDocument();
  });

  it('signs out through the server and then opens the login page afresh', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal('fetch', fetchMock);
    renderAt('/', metaWith(admin));

    await userEvent.click(await screen.findByRole('button', { name: 'Меню аккаунта' }));
    // jsdom has no transitions: the opened dropdown appears in the document
    // but stays hidden to role queries, so the item is looked up among the hidden.
    await userEvent.click(await screen.findByRole('menuitem', { name: 'Выйти', hidden: true }));

    await waitFor(() => expect(leaveFor).toHaveBeenCalledWith('/login'));
    expect(fetchMock).toHaveBeenCalledWith('/api/v1/auth/logout', expect.objectContaining({ method: 'POST' }));
  });
});
