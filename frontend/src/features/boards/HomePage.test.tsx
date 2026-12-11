import { QueryClient } from '@tanstack/react-query';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { App } from '@/app/App';
import { createTestRouter } from '@/app/router';
import { board, detail } from '@/test/boards';
import { admin, hold, stubApi } from '@/test/api';

const privateBoard = { ...board, id: 2, name: 'Сюрприз', description: '', visibility: 'members' as const, members: [admin] };

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('boards page', () => {
  it('lists the boards and marks the private ones', async () => {
    stubApi((path) => (path === '/api/v1/boards' ? Response.json({ boards: [board, privateBoard] }) : Response.json({})));
    render(<App router={createTestRouter('/')} queryClient={new QueryClient()} />);

    const family = await screen.findByRole('link', { name: /Семья/ });
    expect(family).toHaveAttribute('href', '/boards/1');
    expect(screen.getByRole('link', { name: /Сюрприз/ })).toHaveAttribute('href', '/boards/2');
    expect(screen.getByText('Только участники')).toBeInTheDocument();
  });

  it('tells what a board holds: its lists, and how many of their cards are open', async () => {
    const list = (id: number, name: string, open_cards: number) => ({ id, name, open_cards });
    const lists = [list(1, 'Покупки', 3), list(2, 'Дом', 0), list(3, 'Дела', 12), list(4, 'Поход', 1), list(5, 'Дача', 2), list(6, 'Машина', 0), list(7, 'Учёба', 4), list(8, 'Спорт', 5)];
    stubApi((path) => (path === '/api/v1/boards' ? Response.json({ boards: [{ ...board, lists }] }) : Response.json({})));
    render(<App router={createTestRouter('/')} queryClient={new QueryClient()} />);

    const family = await screen.findByRole('link', { name: /Семья/ });
    for (const name of ['Покупки', 'Дом', 'Дела', 'Поход', 'Дача', 'Машина']) expect(within(family).getByText(name), name).toBeInTheDocument();
    // What is not named is counted: three more on a wider screen, two there.
    expect(within(family).getByText('+3')).toBeInTheDocument();
    expect(within(family).getByText('+2')).toBeInTheDocument();
    expect(within(family).queryByText('Учёба')).not.toBeInTheDocument();

    // Whoever hears the row instead of reading it is told what the numbers count.
    expect(family).toHaveTextContent('Покупки, открытых карточек: 3');
    expect(family).toHaveTextContent('Ещё списков: 2');
    // A list with nothing open says so quietly.
    expect(within(family).getByText('Дом').closest('[data-empty]')).not.toBeNull();
  });

  it('keeps the places of the boards while they are on their way, with the button that makes one already there', async () => {
    const boards = hold();
    stubApi((path) => (path === '/api/v1/boards' ? boards.answer : Response.json({})));
    render(<App router={createTestRouter('/')} queryClient={new QueryClient()} />);

    // The page is there, with what it always has; only the boards are still on their way.
    expect(await screen.findByRole('button', { name: 'Новая доска' })).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('Загрузка…');

    boards.release(Response.json({ boards: [board] }));
    expect(await screen.findByRole('link', { name: /Семья/ })).toBeInTheDocument();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('creates a board and opens it', async () => {
    const repair = { ...board, id: 5, name: 'Ремонт', description: '' };
    const fetchMock = stubApi((path, init) => {
      if (path === '/api/v1/boards' && init.method === 'POST') return Response.json(repair, { status: 201 });
      if (path === '/api/v1/boards/5') return Response.json({ ...detail, board: repair, lists: [] });
      return Response.json({ boards: [] });
    });
    render(<App router={createTestRouter('/')} queryClient={new QueryClient()} />);

    expect(await screen.findByText(/Досок пока нет/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Новая доска' }));
    await userEvent.type(await screen.findByRole('textbox', { name: 'Название доски', hidden: true }), 'Ремонт');
    await userEvent.click(screen.getByRole('button', { name: 'Добавить' }));

    expect(await screen.findByRole('heading', { name: 'Ремонт' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Добавить список' })).toBeInTheDocument();
    const [path, init] = fetchMock.mock.calls.find(([, init]) => init?.method === 'POST') as [string, RequestInit];
    expect(path).toBe('/api/v1/boards');
    expect(init.body).toBe(JSON.stringify({ name: 'Ремонт', description: '', visibility: 'all', member_ids: [] }));
  });
});
