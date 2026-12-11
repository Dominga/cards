import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query';

import { del, get, patch, post } from './client';
import type { Attachment, Board, BoardChanges, BoardDetail, BoardListItem, Card, CardChanges, ChecklistItem, Label } from './types';

// Board pages poll in the background so that changes made on another device appear by themselves.
const POLL = 30_000;

export function useBoards() {
  return useQuery({
    queryKey: ['boards'],
    queryFn: () => get<{ boards: BoardListItem[] }>('/boards'),
    staleTime: 10_000,
    refetchInterval: POLL,
  });
}

export function useBoard(id: number, { enabled = true }: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: ['board', id],
    queryFn: () => get<BoardDetail>(`/boards/${id}`),
    staleTime: 10_000,
    refetchInterval: POLL,
    enabled,
  });
}

/** One card with its checklist, for the window it is opened in. */
export function useCard(id: number | null) {
  return useQuery({
    queryKey: ['card', id],
    queryFn: () => get<Card>(`/cards/${id}`),
    enabled: id !== null,
  });
}

function changeBoard(client: QueryClient, id: number, change: (board: BoardDetail) => BoardDetail) {
  client.setQueryData<BoardDetail>(['board', id], (old) => (old ? change(old) : old));
}

/** Brings the board page in line with the server again. */
function refreshBoard(client: QueryClient, boardId: number) {
  client.invalidateQueries({ queryKey: ['board', boardId] });
  // The dated cards of the board are on the calendar too.
  client.invalidateQueries({ queryKey: ['calendar'] });
}

/** Brings the board page and the open card in line with the server again. */
function refreshCard(client: QueryClient, boardId: number) {
  refreshBoard(client, boardId);
  client.invalidateQueries({ queryKey: ['card'] });
}

export function useCreateBoard() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (changes: BoardChanges) => post<Board>('/boards', changes),
    onSuccess: () => client.invalidateQueries({ queryKey: ['boards'] }),
  });
}

export function useUpdateBoard(boardId: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (changes: BoardChanges) => patch<Board>(`/boards/${boardId}`, changes),
    onSuccess: (board) => {
      changeBoard(client, boardId, (old) => ({ ...old, board }));
      client.invalidateQueries({ queryKey: ['boards'] });
    },
  });
}

export function useDeleteBoard() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (boardId: number) => del<void>(`/boards/${boardId}`),
    onSuccess: (_void, boardId) => {
      client.removeQueries({ queryKey: ['board', boardId] });
      client.invalidateQueries({ queryKey: ['boards'] });
    },
  });
}

/**
 * The neighbours of a row put at index, for the server. rows is the order the
 * page already shows, with the row itself in its new place.
 */
export function neighboursOf(rows: { id: number }[], id: number, index: number) {
  const others = rows.filter((row) => row.id !== id);
  return { before_id: others[index - 1]?.id ?? 0, after_id: others[index]?.id ?? 0 };
}

/** Takes a board to another place in the order of the boards. */
export function moveBoardIn(boards: Board[], boardId: number, index: number): Board[] {
  const from = boards.findIndex((board) => board.id === boardId);
  if (from < 0) return boards;
  const next = [...boards];
  const [moved] = next.splice(from, 1);
  next.splice(index, 0, moved);
  return next;
}

export function useMoveBoard() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ boardId, index }: { boardId: number; index: number }) => {
      // The neighbours are read from the picture that already shows the board in place.
      const boards = client.getQueryData<{ boards: Board[] }>(['boards'])?.boards ?? [];
      return post<void>(`/boards/${boardId}/move`, neighboursOf(boards, boardId, index));
    },
    // The boards jump to their places at once; the server is told afterwards.
    onMutate: async ({ boardId, index }) => {
      await client.cancelQueries({ queryKey: ['boards'] });
      const previous = client.getQueryData<{ boards: Board[] }>(['boards']);
      client.setQueryData<{ boards: Board[] }>(['boards'], (old) => (old ? { boards: moveBoardIn(old.boards, boardId, index) } : old));
      return { previous };
    },
    onError: (_error, _variables, context) => {
      if (context?.previous) client.setQueryData(['boards'], context.previous);
    },
    onSettled: () => client.invalidateQueries({ queryKey: ['boards'] }),
  });
}

export function useCreateList(boardId: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (name: string) => post(`/boards/${boardId}/lists`, { name }),
    onSettled: () => refreshBoard(client, boardId),
  });
}

export function useRenameList(boardId: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ listId, name }: { listId: number; name: string }) => patch(`/lists/${listId}`, { name }),
    onSettled: () => refreshBoard(client, boardId),
  });
}

export function useDeleteList(boardId: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (listId: number) => del<void>(`/lists/${listId}`),
    onSuccess: () => refreshBoard(client, boardId),
  });
}

/** Puts a list of the board at another place in the order of the lists. */
export function moveListIn(board: BoardDetail, listId: number, index: number): BoardDetail {
  const from = board.lists.findIndex((list) => list.id === listId);
  if (from < 0) return board;
  const lists = [...board.lists];
  const [moved] = lists.splice(from, 1);
  lists.splice(index, 0, moved);
  return { ...board, lists };
}

export function useMoveList(boardId: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ listId, index }: { listId: number; index: number }) => {
      const board = client.getQueryData<BoardDetail>(['board', boardId]);
      return post<void>(`/lists/${listId}/move`, neighboursOf(board?.lists ?? [], listId, index));
    },
    // The lists jump to their places at once; the server is told afterwards.
    onMutate: async ({ listId, index }) => {
      await client.cancelQueries({ queryKey: ['board', boardId] });
      const previous = client.getQueryData<BoardDetail>(['board', boardId]);
      changeBoard(client, boardId, (old) => moveListIn(old, listId, index));
      return { previous };
    },
    onError: (_error, _variables, context) => {
      if (context?.previous) client.setQueryData(['board', boardId], context.previous);
    },
    onSettled: () => refreshBoard(client, boardId),
  });
}

/** Takes the card to the given place of the list, in the picture of the board the page shows. */
export function moveCardIn(board: BoardDetail, cardId: number, listId: number, index: number): BoardDetail {
  let moved: Card | undefined;
  for (const list of board.lists) {
    const card = list.cards.find((c) => c.id === cardId);
    if (card) {
      moved = card;
      break;
    }
  }
  if (!moved || !board.lists.some((list) => list.id === listId)) return board;
  const inList = { ...moved, list_id: listId };

  return {
    ...board,
    lists: board.lists.map((list) => {
      const others = list.cards.filter((c) => c.id !== cardId);
      if (list.id === listId) return { ...list, cards: [...others.slice(0, index), inList, ...others.slice(index)] };
      return { ...list, cards: others };
    }),
  };
}

export function useMoveCard(boardId: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ cardId, listId, index }: { cardId: number; listId: number; index: number }) => {
      // The neighbours are read from the picture that already shows the card in place.
      const board = client.getQueryData<BoardDetail>(['board', boardId]);
      const cards = board?.lists.find((list) => list.id === listId)?.cards ?? [];
      return post<void>(`/cards/${cardId}/move`, { list_id: listId, ...neighboursOf(cards, cardId, index) });
    },
    // The card jumps to its place at once; the server is told afterwards.
    onMutate: async ({ cardId, listId, index }) => {
      await client.cancelQueries({ queryKey: ['board', boardId] });
      const previous = client.getQueryData<BoardDetail>(['board', boardId]);
      changeBoard(client, boardId, (old) => moveCardIn(old, cardId, listId, index));
      return { previous };
    },
    onError: (_error, _variables, context) => {
      if (context?.previous) client.setQueryData(['board', boardId], context.previous);
    },
    onSettled: () => refreshBoard(client, boardId),
  });
}

export function useCreateCard(boardId: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ listId, title }: { listId: number; title: string }) =>
      post<Card>(`/lists/${listId}/cards`, { title }),
    onSettled: () => refreshBoard(client, boardId),
  });
}

// Changes to one card wait for each other, so that each is based on what the previous one left.
function cardScope(cardId: number) {
  return { id: `card-${cardId}` };
}

// A change built from the card needs the one the page has loaded.
function requireCard(card: Card | undefined): Card {
  if (!card) throw new Error('The card is not loaded');
  return card;
}

/** A change to a card: as given, or built from the card as it is when the change leaves. */
export type CardChange = CardChanges | ((latest: Card) => CardChanges);

/** Saves changes to a card. The answer replaces the open card. */
export function useUpdateCard(boardId: number, cardId: number) {
  const client = useQueryClient();
  return useMutation({
    scope: cardScope(cardId),
    mutationFn: (change: CardChange) => {
      // The version and the card are read when the change leaves, not when it was asked for.
      const current = client.getQueryData<Card>(['card', cardId]);
      const changes = typeof change === 'function' ? change(requireCard(current)) : change;
      const version = current?.version;
      return patch<Card>(`/cards/${cardId}`, version === undefined ? changes : { ...changes, version });
    },
    onSuccess: (card) => {
      // No card comes back when the change cut the user off from it.
      if (card) client.setQueryData(['card', cardId], card);
      refreshCard(client, boardId);
    },
  });
}

export function useSetCardDone(boardId: number, cardId: number) {
  const client = useQueryClient();
  return useMutation({
    scope: cardScope(cardId),
    mutationFn: (done: boolean) => post<Card>(`/cards/${cardId}/${done ? 'done' : 'reopen'}`),
    onSuccess: (card) => {
      client.setQueryData(['card', cardId], card);
      refreshCard(client, boardId);
    },
  });
}

export function useDeleteCard(boardId: number, cardId: number) {
  const client = useQueryClient();
  return useMutation({
    scope: cardScope(cardId),
    mutationFn: () => del<void>(`/cards/${cardId}`),
    onSuccess: () => {
      client.removeQueries({ queryKey: ['card', cardId] });
      refreshBoard(client, boardId);
    },
  });
}

/** Takes an open card to the end of another list of its board. */
export function useMoveCardToList(boardId: number, cardId: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (listId: number) => {
      const board = client.getQueryData<BoardDetail>(['board', boardId]);
      const others = (board?.lists.find((list) => list.id === listId)?.cards ?? []).filter((card) => card.id !== cardId);
      return post<void>(`/cards/${cardId}/move`, { list_id: listId, before_id: others.at(-1)?.id ?? 0, after_id: 0 });
    },
    onSettled: () => refreshCard(client, boardId),
  });
}

export function useSaveLabel(boardId: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (label: { id?: number; name: string; color: string }) =>
      label.id ? patch<Label>(`/labels/${label.id}`, { name: label.name, color: label.color }) : post<Label>(`/boards/${boardId}/labels`, label),
    onSettled: () => refreshCard(client, boardId),
  });
}

export function useDeleteLabel(boardId: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (labelId: number) => del<void>(`/labels/${labelId}`),
    onSettled: () => refreshCard(client, boardId),
  });
}

function putItem(client: QueryClient, cardId: number, item: ChecklistItem) {
  client.setQueryData<Card>(['card', cardId], (old) => {
    if (!old) return old;
    const items = old.checklist ?? [];
    const next = items.some((it) => it.id === item.id)
      ? items.map((it) => (it.id === item.id ? item : it))
      : [...items, item];
    return { ...old, checklist: next, checklist_total: next.length, checklist_done: next.filter((it) => it.checked).length };
  });
}

export function useAddItem(boardId: number, cardId: number) {
  const client = useQueryClient();
  return useMutation({
    scope: cardScope(cardId),
    mutationFn: (text: string) => post<ChecklistItem>(`/cards/${cardId}/checklist`, { text }),
    onSuccess: (item) => putItem(client, cardId, item),
    onSettled: () => refreshCard(client, boardId),
  });
}

export function useUpdateItem(boardId: number, cardId: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ itemId, changes }: { itemId: number; changes: { text?: string; checked?: boolean } }) =>
      patch<ChecklistItem>(`/checklist/${itemId}`, changes),
    onSuccess: (item) => putItem(client, cardId, item),
    onSettled: () => refreshCard(client, boardId),
  });
}

export function useDeleteItem(boardId: number, cardId: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (itemId: number) => del<void>(`/checklist/${itemId}`),
    onSuccess: (_void, itemId) => {
      client.setQueryData<Card>(['card', cardId], (old) => {
        if (!old) return old;
        const items = (old.checklist ?? []).filter((it) => it.id !== itemId);
        return { ...old, checklist: items, checklist_total: items.length, checklist_done: items.filter((it) => it.checked).length };
      });
      refreshCard(client, boardId);
    },
  });
}

function putAttachment(client: QueryClient, cardId: number, attachment: Attachment) {
  client.setQueryData<Card>(['card', cardId], (old) =>
    old ? { ...old, attachments: [...(old.attachments ?? []), attachment], attachment_count: (old.attachment_count ?? 0) + 1 } : old,
  );
}

/** Adds a file to a card. The files are sent one by one, each in a request of its own. */
export function useUploadAttachment(boardId: number, cardId: number) {
  const client = useQueryClient();
  return useMutation({
    scope: cardScope(cardId),
    mutationFn: (file: File) => {
      const body = new FormData();
      body.append('file', file);
      return post<Attachment>(`/cards/${cardId}/attachments`, body);
    },
    onSuccess: (attachment) => {
      putAttachment(client, cardId, attachment);
      refreshCard(client, boardId);
    },
  });
}

export function useDeleteAttachment(boardId: number, cardId: number) {
  const client = useQueryClient();
  return useMutation({
    scope: cardScope(cardId),
    mutationFn: (attachmentId: number) => del<void>(`/attachments/${attachmentId}`),
    onSuccess: (_void, attachmentId) => {
      client.setQueryData<Card>(['card', cardId], (old) => {
        if (!old) return old;
        const attachments = (old.attachments ?? []).filter((a) => a.id !== attachmentId);
        return { ...old, attachments, attachment_count: attachments.length };
      });
      refreshCard(client, boardId);
    },
  });
}
