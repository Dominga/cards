import { QueryClient } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { App } from '@/app/App';
import { createTestRouter } from '@/app/router';
import type { Card } from '@/shared/api/types';
import { detail, fullCard } from '@/test/boards';
import { meta, stubApi } from '@/test/api';

/** Answers GET /cards/1 with the card, and every other request with an empty object. */
function renderBoard(cardAnswer: Card = fullCard) {
  const fetchMock = stubApi((path) => {
    if (path === '/api/v1/boards/1') return Response.json(detail);
    if (path === '/api/v1/cards/1') return Response.json(cardAnswer);
    return Response.json({});
  });
  render(<App router={createTestRouter('/boards/1')} queryClient={new QueryClient()} />);
  return fetchMock;
}

/** The one request the page sent with a method other than GET. */
async function waitForWrite(fetchMock: ReturnType<typeof stubApi>) {
  await waitFor(() => {
    expect(fetchMock.mock.calls.some(([, init]) => init?.method && init.method !== 'GET')).toBe(true);
  });
  return fetchMock.mock.calls.find(([, init]) => init?.method && init.method !== 'GET') as [string, RequestInit];
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('board page', () => {
  it('shows the lists side by side with their cards', async () => {
    renderBoard();

    expect(await screen.findByRole('heading', { name: 'Семья' })).toBeInTheDocument();
    expect(screen.getByText('Покупки')).toBeInTheDocument();
    expect(screen.getByText('Дом')).toBeInTheDocument();
    expect(screen.getByText('Карточка 1')).toBeInTheDocument();
    expect(screen.getByText('Карточка 5')).toBeInTheDocument();
  });

  it('adds a list from the end of the board', async () => {
    const fetchMock = renderBoard();

    await userEvent.click(await screen.findByRole('button', { name: 'Добавить список' }));
    await userEvent.type(screen.getByRole('textbox', { name: 'Название списка' }), 'Дела{enter}');

    const [path, init] = await waitForWrite(fetchMock);
    expect(path).toBe('/api/v1/boards/1/lists');
    expect(init.body).toBe(JSON.stringify({ name: 'Дела' }));
  });

  it('opens a card in its window and completes it from there', async () => {
    // The server answers the completion with the card as it is afterwards.
    // The server keeps the card as it is: asked again later, it is still done.
    let current = fullCard;
    const fetchMock = renderBoard();
    fetchMock.mockImplementation((input: string | URL | Request) => {
      const path = String(input);
      if (path === '/api/v1/cards/1/done') current = { ...fullCard, done_at: '2026-12-10T12:00:00Z', version: 2 };
      if (path === '/api/v1/cards/1') return Response.json(current);
      return Response.json(path === '/api/v1/boards/1' ? detail : path === '/api/v1/meta' ? meta : {});
    });

    await userEvent.click(await screen.findByText('Карточка 1'));

    const dialog = await screen.findByRole('dialog');
    expect(await within(dialog).findByText('Купить всё по списку')).toBeInTheDocument();
    expect(within(dialog).getByRole('textbox', { name: 'Хлеб' })).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Метка' })).toBeInTheDocument();

    await userEvent.click(within(dialog).getByRole('button', { name: 'Готово' }));
    const [path, init] = await waitForWrite(fetchMock);
    expect(path).toBe('/api/v1/cards/1/done');
    expect(init.method).toBe('POST');

    // The window says that the card is done and no longer offers to move it.
    // Two ways back are offered: in the note and at the bottom of the window.
    await waitFor(() => expect(within(dialog).getAllByRole('button', { name: 'Вернуть на доску' })).toHaveLength(2));
    expect(within(dialog).getByText('Выполнено 10 дек.')).toBeInTheDocument();
    expect(within(dialog).getByRole('combobox', { name: 'Список' })).toBeDisabled();
  });

  it('refuses to take the last member off a private card without asking the server', async () => {
    const privateCard: Card = { ...fullCard, visibility: 'members' };
    const fetchMock = renderBoard(privateCard);

    await userEvent.click(await screen.findByText('Карточка 1'));
    const dialog = await screen.findByRole('dialog');
    // Backspace takes the last chosen member off, the way it does for everyone who has no mouse.
    await userEvent.type(await within(dialog).findByRole('combobox', { name: 'Участники' }), '{Backspace}');

    expect(await screen.findByText('У частной доски, карточки или события должен остаться хотя бы один участник.')).toBeInTheDocument();
    expect(fetchMock.mock.calls.every(([, init]) => !init?.method || init.method === 'GET')).toBe(true);
  });
});
