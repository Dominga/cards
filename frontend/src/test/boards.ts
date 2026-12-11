import type { BoardDetail, BoardListItem, Card, Label } from '@/shared/api/types';
import { admin } from './api';

const now = '2026-12-10T09:00:00Z';

export const board: BoardListItem = {
  id: 1,
  name: 'Семья',
  description: 'Покупки, дом и дела',
  visibility: 'all',
  created_at: now,
  members: [],
  lists: [
    { id: 1, name: 'Покупки', open_cards: 3 },
    { id: 2, name: 'Дом', open_cards: 0 },
  ],
};

export const label: Label = { id: 1, name: 'Деньги', color: '#2f9e44' };

export function card(id: number, list_id: number): Card {
  return {
    id,
    board_id: 1,
    list_id,
    title: `Карточка ${id}`,
    description: '',
    visibility: 'all',
    start_date: '',
    start_time: '',
    due_date: '',
    due_time: '',
    recurrence: '',
    in_reminders: false,
    created_at: now,
    updated_at: now,
    version: 1,
    labels: [],
    members: [],
    checklist_done: 0,
    checklist_total: 0,
    attachment_count: 0,
  };
}

/** A board of two lists, the first with three cards and the second with two. */
export const detail: BoardDetail = {
  board,
  labels: [label],
  done: [],
  lists: [
    { id: 1, name: 'Покупки', cards: [card(1, 1), card(2, 1), card(3, 1)] },
    { id: 2, name: 'Дом', cards: [card(4, 2), card(5, 2)] },
  ],
};

/** One card as the API answers when it is asked for alone: with its checklist. */
export const fullCard: Card = {
  ...card(1, 1),
  description: 'Купить всё по списку',
  labels: [label],
  members: [admin],
  checklist: [
    { id: 1, text: 'Хлеб', checked: false },
    { id: 2, text: 'Молоко', checked: true },
  ],
  checklist_done: 1,
  checklist_total: 2,
};
