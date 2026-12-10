import type { CalendarData, Card, Event } from '@/shared/api/types';

import { admin } from './api';
import { card } from './boards';

const now = '2026-12-10T09:00:00Z';

/** An evening at the cinema: two hours, green, with a reminder an hour before. */
export const party: Event = {
  id: 2,
  title: 'Кино всей семьёй',
  notes: 'Взять попкорн',
  location: 'Кинотеатр в торговом центре',
  start_at: '2026-12-12T16:00:00Z',
  end_at: '2026-12-12T18:00:00Z',
  all_day: false,
  color: '#2f9e44',
  reminder_minutes: 60,
  visibility: 'all',
  members: [],
  created_at: now,
  updated_at: now,
  version: 3,
};

/** A week away, as whole days. */
export const trip: Event = {
  id: 4,
  title: 'Отпуск',
  notes: '',
  location: '',
  start_at: '2026-12-24',
  end_at: '2026-12-30',
  all_day: true,
  color: '#1971c2',
  reminder_minutes: null,
  visibility: 'all',
  members: [],
  created_at: now,
  updated_at: now,
  version: 1,
};

/** A private evening: only its members know about it. */
export const secret: Event = {
  id: 5,
  title: 'Свидание',
  notes: '',
  location: 'Ресторан на набережной',
  start_at: '2026-12-14T17:00:00Z',
  end_at: '2026-12-14T19:00:00Z',
  all_day: false,
  color: '#e03131',
  reminder_minutes: 30,
  visibility: 'members',
  members: [admin],
  created_at: now,
  updated_at: now,
  version: 2,
};

/** A card with a time to be done at. */
export const dated: Card = { ...card(7, 1), title: 'Записаться к стоматологу', due_date: '2026-12-17', due_time: '10:30' };

export const calendar: CalendarData = { events: [trip, party, secret], cards: [dated] };
