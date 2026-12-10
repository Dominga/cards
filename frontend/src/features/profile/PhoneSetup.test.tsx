import { QueryClient } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import i18next from 'i18next';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { App } from '@/app/App';
import { createTestRouter } from '@/app/router';
import { setCsrfToken } from '@/shared/api/client';
import { meta, stubApi } from '@/test/api';

beforeEach(() => {
  setCsrfToken(null);
});

afterEach(async () => {
  delete meta.caldav_url;
  await i18next.changeLanguage('ru');
});

describe('the setup of an iPhone', () => {
  it('shows the address the server knows and copies it', async () => {
    meta.caldav_url = 'https://cards.example.com/caldav/';
    stubApi();
    render(<App router={createTestRouter('/profile')} queryClient={new QueryClient()} />);

    const address = await screen.findByLabelText('Адрес CalDAV');
    expect(address).toHaveValue('https://cards.example.com/caldav/');
    // The steps name the calendars the account will show.
    expect(screen.getByText(/Cards: Напоминания/)).toBeInTheDocument();

    await userEvent.setup().click(screen.getByRole('button', { name: 'Скопировать' }));
    expect(await screen.findByRole('button', { name: 'Скопировано' })).toBeInTheDocument();
    expect(await navigator.clipboard.readText()).toBe('https://cards.example.com/caldav/');
  });

  it('falls back to the address the app is opened by', async () => {
    stubApi();
    render(<App router={createTestRouter('/profile')} queryClient={new QueryClient()} />);

    expect(await screen.findByLabelText('Адрес CalDAV')).toHaveValue('http://localhost:3000/caldav/');
  });

  it('speaks the language of the account', async () => {
    stubApi();
    render(<App router={createTestRouter('/profile')} queryClient={new QueryClient()} />);
    await screen.findByLabelText('Адрес CalDAV');

    await i18next.changeLanguage('en');

    expect(await screen.findByRole('heading', { name: 'iPhone: Calendar and Reminders' })).toBeInTheDocument();
    expect(screen.getByLabelText('CalDAV address')).toBeInTheDocument();
    expect(screen.getByText(/Cards: Reminders/)).toBeInTheDocument();
  });

  it('says when the address could not be copied', async () => {
    stubApi();
    render(<App router={createTestRouter('/profile')} queryClient={new QueryClient()} />);
    const user = userEvent.setup();
    // The setup of user-event puts a clipboard of its own there; it is refused after it.
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: vi.fn().mockRejectedValue(new Error('denied')) },
      configurable: true,
    });
    await user.click(await screen.findByRole('button', { name: 'Скопировать' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('Не удалось скопировать адрес');
    expect(screen.queryByRole('button', { name: 'Скопировано' })).not.toBeInTheDocument();
    delete (navigator as { clipboard?: unknown }).clipboard;
  });
});
