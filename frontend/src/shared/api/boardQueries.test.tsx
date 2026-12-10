import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { setCsrfToken } from '@/shared/api/client';
import { moveBoardIn, moveCardIn, moveListIn, neighboursOf, useMoveBoard, useMoveCard, useMoveCardToList, useMoveList, useUpdateCard } from '@/shared/api/boardQueries';
import type { Board, BoardDetail, Card } from '@/shared/api/types';
import { board, card, detail, label } from '@/test/boards';
import { stubApi } from '@/test/api';

const ids = (cards: Card[]) => cards.map((one) => one.id);

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('the picture of a board while a move is on its way', () => {
  it('takes a card to the top, to the middle and to another list', () => {
    const top = moveCardIn(detail, 3, 1, 0);
    expect(ids(top.lists[0].cards)).toEqual([3, 1, 2]);

    const middle = moveCardIn(detail, 3, 1, 1);
    expect(ids(middle.lists[0].cards)).toEqual([1, 3, 2]);

    const other = moveCardIn(detail, 2, 2, 1);
    expect(ids(other.lists[0].cards)).toEqual([1, 3]);
    expect(ids(other.lists[1].cards)).toEqual([4, 2, 5]);
    // The card itself now lies on the other list.
    expect(other.lists[1].cards[1].list_id).toBe(2);
  });

  it('leaves the board alone when the card is not on it', () => {
    expect(moveCardIn(detail, 99, 1, 0)).toBe(detail);
    expect(moveCardIn(detail, 1, 99, 0)).toBe(detail);
  });

  it('moves a list and a board', () => {
    expect(moveListIn(detail, 2, 0).lists.map((list) => list.id)).toEqual([2, 1]);
    const boards = [board, { ...board, id: 2 }, { ...board, id: 3 }];
    expect(moveBoardIn(boards, 1, 2).map((one) => one.id)).toEqual([2, 3, 1]);
    expect(moveBoardIn(boards, 99, 0)).toBe(boards);
  });
});

describe('neighbours of a moved row', () => {
  const rows = [{ id: 10 }, { id: 20 }, { id: 30 }];

  it('are read from the order without the row itself', () => {
    expect(neighboursOf(rows, 30, 0)).toEqual({ before_id: 0, after_id: 10 });
    expect(neighboursOf(rows, 10, 1)).toEqual({ before_id: 20, after_id: 30 });
    expect(neighboursOf(rows, 10, 2)).toEqual({ before_id: 30, after_id: 0 });
  });
});

describe('moves as the server receives them', () => {
  const noContent = () => new Response(null, { status: 204 });

  function clientWith(boards?: Board[]) {
    const client = new QueryClient();
    client.setQueryData(['board', 1], detail);
    if (boards) client.setQueryData(['boards'], { boards });
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;
    return { client, wrapper };
  }

  it('names the cards around the place of a moved card, not the card itself', async () => {
    setCsrfToken('csrf-token');
    const fetchMock = stubApi(noContent);
    const { client, wrapper } = clientWith();
    const { result } = renderHook(() => useMoveCard(1), { wrapper });

    // To the top of its list: the page already shows it there.
    await act(() => result.current.mutateAsync({ cardId: 2, listId: 1, index: 0 }));
    expect(ids(client.getQueryData<BoardDetail>(['board', 1])!.lists[0].cards)).toEqual([2, 1, 3]);
    expect(fetchMock.mock.calls[0][0]).toBe('/api/v1/cards/2/move');
    expect(fetchMock.mock.calls[0][1]?.body).toBe(JSON.stringify({ list_id: 1, before_id: 0, after_id: 1 }));

    // To the end of another list.
    await act(() => result.current.mutateAsync({ cardId: 2, listId: 2, index: 2 }));
    expect(fetchMock.mock.calls[1][1]?.body).toBe(JSON.stringify({ list_id: 2, before_id: 5, after_id: 0 }));
  });

  it('puts a moved card back when the server refuses', async () => {
    stubApi(() => Response.json({ error: 'validation', message: 'No.' }, { status: 400 }));
    const { client, wrapper } = clientWith();
    const { result } = renderHook(() => useMoveCard(1), { wrapper });

    await act(async () => {
      await expect(result.current.mutateAsync({ cardId: 2, listId: 1, index: 0 })).rejects.toThrow();
    });
    expect(ids(client.getQueryData<BoardDetail>(['board', 1])!.lists[0].cards)).toEqual([1, 2, 3]);
  });

  it('names the lists around a moved list', async () => {
    const fetchMock = stubApi(noContent);
    const { result } = renderHook(() => useMoveList(1), { wrapper: clientWith().wrapper });

    await act(() => result.current.mutateAsync({ listId: 2, index: 0 }));
    expect(fetchMock.mock.calls[0][0]).toBe('/api/v1/lists/2/move');
    expect(fetchMock.mock.calls[0][1]?.body).toBe(JSON.stringify({ before_id: 0, after_id: 1 }));
  });

  it('names the boards around a moved board', async () => {
    const fetchMock = stubApi(noContent);
    const boards = [board, { ...board, id: 2 }, { ...board, id: 3 }];
    const { result } = renderHook(() => useMoveBoard(), { wrapper: clientWith(boards).wrapper });

    await act(() => result.current.mutateAsync({ boardId: 1, index: 2 }));
    expect(fetchMock.mock.calls[0][0]).toBe('/api/v1/boards/1/move');
    expect(fetchMock.mock.calls[0][1]?.body).toBe(JSON.stringify({ before_id: 3, after_id: 0 }));
  });

  it('takes an open card to the end of the chosen list', async () => {
    const fetchMock = stubApi(noContent);
    const { result } = renderHook(() => useMoveCardToList(1, 1), { wrapper: clientWith().wrapper });

    await act(() => result.current.mutateAsync(2));
    expect(fetchMock.mock.calls[0][1]?.body).toBe(JSON.stringify({ list_id: 2, before_id: 5, after_id: 0 }));
  });
});

describe('changes to the open card', () => {
  it('builds each change on the card as the change before it left it', async () => {
    setCsrfToken('csrf-token');
    const fetchMock = stubApi((_path, init) => {
      const body = JSON.parse(String(init.body));
      return Response.json({
        ...card(7, 1),
        labels: body.label_ids.map((id: number) => ({ ...label, id, name: `Метка ${id}` })),
        version: body.version + 1,
      });
    });
    const client = new QueryClient();
    client.setQueryData(['card', 7], { ...card(7, 1), version: 3 });
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;
    const { result } = renderHook(() => useUpdateCard(1, 7), { wrapper });

    // Two labels are put on one right after the other, before the first answer comes back.
    const first = result.current.mutateAsync((latest) => ({ label_ids: [...latest.labels.map((one) => one.id), 1] }));
    const second = result.current.mutateAsync((latest) => ({ label_ids: [...latest.labels.map((one) => one.id), 2] }));
    await act(async () => {
      await first;
      await second;
    });

    const bodies = fetchMock.mock.calls.map(([, init]) => JSON.parse(String(init?.body)));
    expect(bodies).toEqual([
      { label_ids: [1], version: 3 },
      { label_ids: [1, 2], version: 4 },
    ]);
  });
});
