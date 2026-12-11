import { QueryClient } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import i18next from 'i18next';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { App } from '@/app/App';
import { createTestRouter } from '@/app/router';
import { setCsrfToken } from '@/shared/api/client';
import { admin, headerOf, stubApi } from '@/test/api';

beforeEach(() => {
  setCsrfToken(null);
});

afterEach(async () => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
  // The scheme a test chose must not stay for the tests that render no provider.
  document.documentElement.removeAttribute('data-mantine-color-scheme');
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

  it('changes the color scheme of this browser and keeps the choice there', async () => {
    const fetchMock = stubApi();
    render(<App router={createTestRouter('/profile')} queryClient={new QueryClient()} />);

    await userEvent.click(await screen.findByRole('radio', { name: 'Тёмная' }));

    expect(document.documentElement).toHaveAttribute('data-mantine-color-scheme', 'dark');
    expect(window.localStorage.getItem('mantine-color-scheme-value')).toBe('dark');
    expect(document.querySelector('meta[name="theme-color"]')).toHaveAttribute('content', '#242424');
    // The choice belongs to the browser: nothing goes to the account.
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('follows the system again and tells the browser the color of a light header', async () => {
    stubApi();
    render(<App router={createTestRouter('/profile')} queryClient={new QueryClient()} />);

    await userEvent.click(await screen.findByRole('radio', { name: 'Тёмная' }));
    await userEvent.click(await screen.findByRole('radio', { name: 'Как в системе' }));

    expect(window.localStorage.getItem('mantine-color-scheme-value')).toBe('auto');
    // The system of the tests is light: matchMedia answers no to the dark scheme.
    expect(document.documentElement).toHaveAttribute('data-mantine-color-scheme', 'light');
    expect(document.querySelector('meta[name="theme-color"]')).toHaveAttribute('content', '#ffffff');
  });

  it('keeps the zone of the account', async () => {
    const fetchMock = stubApi(() => Response.json({ ...admin, time_zone: 'Asia/Yekaterinburg' }));
    render(<App router={createTestRouter('/profile')} queryClient={new QueryClient()} />);

    // The list of the zones is long: it is searched by typing.
    const zone = await screen.findByRole('combobox', { name: 'Часовой пояс аккаунта' });
    await userEvent.click(zone);
    await userEvent.type(zone, 'Yekaterinburg');
    // jsdom has no layout: the list of options never leaves the transition that reveals it.
    await userEvent.click(await screen.findByRole('option', { name: 'Asia/Yekaterinburg', hidden: true }));

    expect(await screen.findByText('Сохранено.')).toBeInTheDocument();
    expect(fetchMock.mock.calls[1][0]).toBe('/api/v1/auth/preferences');
    expect((fetchMock.mock.calls[1][1] as RequestInit).body).toBe(JSON.stringify({ time_zone: 'Asia/Yekaterinburg' }));
    expect(zone).toHaveValue('Asia/Yekaterinburg');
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
