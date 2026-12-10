import dayjs from 'dayjs';
import { describe, expect, it } from 'vitest';

import { calendar, dated, party, trip } from '@/test/calendar';
import { card } from '@/test/boards';
import { browserZone } from '@/shared/lib/zone';

import { calendarEntries, calendarRange, cardEntries, eventEntry, isAllDay } from './calendar';

/** The local clock of the calendar, as dayjs writes it. */
const at = (value: string) => dayjs(value).format('YYYY-MM-DD HH:mm:ss');
const both = { events: true, cards: true };
// A zone on the clock of the browser: what an account without one speaks in.
const here = browserZone();

describe('calendarRange', () => {
  it('covers a month with whole weeks and a week of margin on each side', () => {
    // December 2026 begins on a Tuesday and ends on a Thursday.
    expect(calendarRange('month', '2026-12-10', here)).toEqual({
      from: dayjs('2026-11-23').format(),
      to: dayjs('2027-01-11').format(),
      from_date: '2026-11-23',
      to_date: '2027-01-10',
    });
  });

  it('takes the Monday of a week and the day itself', () => {
    expect(calendarRange('week', '2026-12-10', here)).toMatchObject({ from_date: '2026-11-30', to_date: '2026-12-20' });
    expect(calendarRange('day', '2026-12-10', here)).toMatchObject({ from_date: '2026-12-03', to_date: '2026-12-17' });
  });

  it('begins and ends its days on the clock of the zone', () => {
    // Yekaterinburg is five hours ahead of Greenwich all year.
    const range = calendarRange('day', '2026-12-10', 'Asia/Yekaterinburg');
    expect(range).toMatchObject({ from_date: '2026-12-03', to_date: '2026-12-17' });
    expect(new Date(range.from).toISOString()).toBe('2026-12-02T19:00:00.000Z');
    expect(new Date(range.to).toISOString()).toBe('2026-12-17T19:00:00.000Z');
  });

  it('follows a change of the clocks of the zone', () => {
    // Berlin goes over to summer time on 29 March 2026.
    const before = calendarRange('week', '2026-03-22', 'Europe/Berlin');
    const after = calendarRange('week', '2026-03-29', 'Europe/Berlin');
    expect(new Date(before.from).toISOString()).toBe('2026-03-08T23:00:00.000Z');
    expect(new Date(after.to).toISOString()).toBe('2026-04-05T22:00:00.000Z');
  });

  it('names the instants at which the first day begins and the day after the last one', () => {
    const range = calendarRange('month', '2026-12-10', here);
    expect(dayjs(range.from).format('YYYY-MM-DD HH:mm')).toBe('2026-11-23 00:00');
    expect(dayjs(range.to).format('YYYY-MM-DD HH:mm')).toBe('2027-01-11 00:00');
  });
});

describe('entries of the calendar', () => {
  it('shows an all-day event as whole days, the day after the last one included', () => {
    const entry = eventEntry(trip, here);
    expect(entry).toMatchObject({ id: 'event-4', start: '2026-12-24 00:00:00', end: '2026-12-31 00:00:00', color: '#1971c2' });
    expect(isAllDay(entry)).toBe(true);
  });

  it('shows an event with a time by the local clock', () => {
    const entry = eventEntry(party, here);
    expect(entry).toMatchObject({ start: at('2026-12-12T16:00:00Z'), end: at('2026-12-12T18:00:00Z') });
    expect(isAllDay(entry)).toBe(false);
  });

  it('shows an event with a time on the clock of the zone', () => {
    const entry = eventEntry(party, 'Asia/Yekaterinburg');
    expect(entry).toMatchObject({ start: '2026-12-12 21:00:00', end: '2026-12-12 23:00:00' });
  });

  it('gives an event without a color of its own the default one', () => {
    expect(eventEntry({ ...party, color: '' }, here).color).toBe('blue');
  });

  it('shows a card as whole days from the day it starts to the day it is due', () => {
    const entries = cardEntries({ ...card(7, 1), start_date: '2026-12-20', due_date: '2026-12-24' });
    expect(entries).toHaveLength(1);
    expect(entries[0]).toMatchObject({ id: 'card-7-span', start: '2026-12-20 00:00:00', end: '2026-12-25 00:00:00', color: 'gray' });
    expect(isAllDay(entries[0])).toBe(true);
  });

  it('stands a card with a time to be done at on that time, an hour long', () => {
    const entries = cardEntries(dated);
    expect(entries).toMatchObject([{ id: 'card-7-due', start: '2026-12-17 10:30:00', end: '2026-12-17 11:30:00' }]);
    expect(isAllDay(entries[0])).toBe(false);
  });

  it('shows a card with a time to start and a time to be due at both of them', () => {
    const entries = cardEntries({ ...card(7, 1), start_date: '2026-12-10', start_time: '09:00', due_date: '2026-12-12', due_time: '18:00' });
    expect(entries.map((entry) => entry.id)).toEqual(['card-7-start', 'card-7-due']);
    // Both at the same moment are one.
    expect(cardEntries({ ...card(7, 1), start_date: '2026-12-12', start_time: '18:00', due_date: '2026-12-12', due_time: '18:00' })).toHaveLength(1);
  });

  it('stands a card on the day it starts when it has no day to be due', () => {
    expect(cardEntries({ ...card(7, 1), start_date: '2026-12-05' })).toMatchObject([{ id: 'card-7-start', start: '2026-12-05 00:00:00', end: '2026-12-06 00:00:00' }]);
    expect(cardEntries({ ...card(7, 1), start_date: '2026-12-05', start_time: '12:00' })).toMatchObject([{ end: '2026-12-05 13:00:00' }]);
  });

  it('has nothing for a card without dates', () => {
    expect(cardEntries(card(7, 1))).toEqual([]);
  });

  it('shows the layers that are on', () => {
    expect(calendarEntries(calendar, both, here)).toHaveLength(4);
    expect(calendarEntries(calendar, { events: true, cards: false }, here).map((entry) => entry.id)).toEqual(['event-4', 'event-2', 'event-5']);
    expect(calendarEntries(calendar, { events: false, cards: true }, here).map((entry) => entry.id)).toEqual(['card-7-due']);
    expect(calendarEntries(calendar, { events: false, cards: false }, here)).toEqual([]);
    expect(calendarEntries(undefined, both, here)).toEqual([]);
  });
});
