import { QueryClient } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import i18next from 'i18next';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { App } from '@/app/App';
import { createTestRouter } from '@/app/router';
import { setCsrfToken } from '@/shared/api/client';
import type { Meta, PublicUser } from '@/shared/api/types';

const admin: PublicUser = {
  id: 1,
  username: 'admin',
  display_name: 'Alex',
  is_admin: true,
  locale: 'ru',
  reminders_scope: 'all',
  disabled: false,
};

const meta: Meta = {
  app: 'cards',
  version: 'test',
  user: admin,
  csrf: 'csrf-token',
  setup_required: false,
  max_attachment_bytes: 26_214_400,
  allday_reminder: '09:00',
};

type Handler = (path: string, init: RequestInit) => Response;

/** Stands in for the API: answers the session question and lists every other request. */
function stubApi(onRequest?: Handler) {
  const fetchMock = vi.fn((input: string | URL | Request, init?: RequestInit) => {
    const path = String(input);
    if (path === '/api/v1/meta') return Response.json(meta);
    return onRequest?.(path, init ?? {}) ?? Response.json({});
  });
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

/** The header a request carried, if any. */
function headerOf(call: unknown[], name: string): string | null {
  return new Headers((call[1] as RequestInit | undefined)?.headers).get(name);
}

beforeEach(() => {
  setCsrfToken(null);
});

afterEach(async () => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
  await i18next.changeLanguage('ru');
});

describe('profile page', () => {
  it('takes the CSRF token from the server on a page load', async () => {
    const fetchMock = stubApi(() => Response.json({ ...admin, display_name: 'Алексей' }));
    render(<App router={createTestRouter('/profile')} queryClient={new QueryClient()} />);

    const name = await screen.findByLabelText('Имя');
    await userEvent.clear(name);
    await userEvent.type(name, 'Алексей');
    await userEvent.tab();

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
    const [path, init] = fetchMock.mock.calls[1] as [string, RequestInit];
    expect(path).toBe('/api/v1/auth/preferences');
    expect(init.method).toBe('PATCH');
    expect(init.body).toBe(JSON.stringify({ display_name: 'Алексей' }));
    expect(headerOf(fetchMock.mock.calls[1], 'X-CSRF-Token')).toBe('csrf-token');
  });

  it('switches the language and reports it in the new one', async () => {
    const fetchMock = stubApi(() => Response.json({ ...admin, locale: 'en' }));
    render(<App router={createTestRouter('/profile')} queryClient={new QueryClient()} />);

    // The keys alone pick the option after the selected one: jsdom has no layout,
    // so the opened list of options never leaves the transition that reveals it.
    const language = await screen.findByRole('combobox', { name: 'Язык интерфейса' });
    language.focus();
    await userEvent.keyboard('{ArrowDown}');
    await userEvent.keyboard('{ArrowDown}');
    await userEvent.keyboard('{Enter}');

    expect(await screen.findByRole('heading', { name: 'Profile' })).toBeInTheDocument();
    expect(screen.getByText('Saved.')).toBeInTheDocument();
    expect(screen.queryByText('Сохранено.')).not.toBeInTheDocument();
    expect(window.localStorage.getItem('cards.locale')).toBe('en');
    const [path, init] = fetchMock.mock.calls[1] as [string, RequestInit];
    expect(path).toBe('/api/v1/auth/preferences');
    expect(init.body).toBe(JSON.stringify({ locale: 'en' }));
  });

  it('explains a wrong current password', async () => {
    stubApi(() =>
      Response.json({ error: 'wrong_password', message: 'Wrong password.' }, { status: 400 }),
    );
    render(<App router={createTestRouter('/profile')} queryClient={new QueryClient()} />);

    await userEvent.type(await screen.findByLabelText('Текущий пароль'), 'wrong-password');
    await userEvent.type(screen.getByLabelText('Новый пароль'), 'NewPassword1!');
    await userEvent.type(screen.getByLabelText('Новый пароль ещё раз'), 'NewPassword1!');
    await userEvent.click(screen.getByRole('button', { name: 'Сменить пароль' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('Текущий пароль неверен.');
  });

  it('keeps mismatched new passwords from being sent', async () => {
    const fetchMock = stubApi();
    render(<App router={createTestRouter('/profile')} queryClient={new QueryClient()} />);

    await userEvent.type(await screen.findByLabelText('Текущий пароль'), 'Changeme123!');
    await userEvent.type(screen.getByLabelText('Новый пароль'), 'NewPassword1!');
    await userEvent.type(screen.getByLabelText('Новый пароль ещё раз'), 'OtherPassword1!');
    await userEvent.click(screen.getByRole('button', { name: 'Сменить пароль' }));

    expect(await screen.findByText('Пароли не совпадают.')).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
