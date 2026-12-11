import { QueryClient } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { App } from '@/app/App';
import { createTestRouter } from '@/app/router';
import { ApiError, setCsrfToken } from '@/shared/api/client';
import type { Meta } from '@/shared/api/types';
import { errorKey } from '@/shared/api/errors';

const meta: Meta = {
  app: 'cards',
  version: 'test',
  user: null,
  setup_required: false,
  max_attachment_bytes: 0,
  allday_reminder: '09:00',
};

function renderLogin() {
  const queryClient = new QueryClient();
  queryClient.setQueryData(['meta'], meta);
  setCsrfToken(null);
  render(<App router={createTestRouter('/login')} queryClient={queryClient} />);
}

const session = {
  user: {
    id: 1,
    username: 'admin',
    display_name: 'Alex',
    is_admin: true,
    locale: 'ru',
    time_zone: '',
    reminders_scope: 'all',
    disabled: false,
  },
  csrf: 'csrf-token',
};

afterEach(() => vi.unstubAllGlobals());

describe('login page', () => {
  it('names the app above its form', async () => {
    renderLogin();

    expect(await screen.findByText('Cards')).toBeInTheDocument();
    expect(screen.getByText('Семейная доска и календарь')).toBeInTheDocument();
  });

  it('explains wrong credentials without saying which part is wrong', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        Response.json({ error: 'invalid_credentials', message: 'Wrong user name or password.' }, { status: 401 }),
      ),
    );
    renderLogin();

    await userEvent.type(await screen.findByLabelText('Имя пользователя'), 'admin');
    await userEvent.type(screen.getByLabelText('Пароль'), 'wrong-password');
    await userEvent.click(screen.getByRole('button', { name: 'Войти' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('Неверное имя пользователя или пароль.');
  });

  it('signs in and opens the boards page', async () => {
    const fetchMock = vi.fn().mockResolvedValue(Response.json(session));
    vi.stubGlobal('fetch', fetchMock);
    renderLogin();

    await userEvent.type(await screen.findByLabelText('Имя пользователя'), 'admin');
    await userEvent.type(screen.getByLabelText('Пароль'), 'Changeme123!');
    await userEvent.click(screen.getByRole('button', { name: 'Войти' }));

    expect(await screen.findByRole('heading', { name: 'Доски' })).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/auth/login',
      expect.objectContaining({ method: 'POST', body: JSON.stringify({ username: 'admin', password: 'Changeme123!' }) }),
    );
  });
});

describe('error keys', () => {
  it('maps server error codes to explanations', () => {
    expect(errorKey(new ApiError(401, 'invalid_credentials', ''))).toBe('auth.errors.invalidCredentials');
    expect(errorKey(new ApiError(409, 'username_taken', ''))).toBe('users.errors.taken');
    expect(errorKey(new ApiError(409, 'never_seen_before', ''))).toBe('errors.unknown');
  });

  it('treats a failed network request as such', () => {
    expect(errorKey(new TypeError('Failed to fetch'))).toBe('errors.network');
  });
});

describe('expired session', () => {
  it('drops the session when an API call is answered with 401', async () => {
    setCsrfToken('csrf-token');
    const handler = vi.fn();
    const { setUnauthorizedHandler } = await import('@/shared/api/client');
    setUnauthorizedHandler(handler);
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(Response.json({ error: 'unauthorized', message: '' }, { status: 401 })),
    );
    const { get } = await import('@/shared/api/client');

    await expect(get('/users')).rejects.toBeInstanceOf(ApiError);

    await waitFor(() => expect(handler).toHaveBeenCalledTimes(1));
    setUnauthorizedHandler(null);
  });
});
