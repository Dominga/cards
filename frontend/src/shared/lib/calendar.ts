import { isAllDayEvent, isMultidayEvent, type ScheduleEventData } from '@mantine/schedule';
import dayjs from 'dayjs';

import type { CalendarData, Card, Event } from '@/shared/api/types';
import { inZone, instantOf } from '@/shared/lib/zone';

export type CalendarView = 'month' | 'week' | 'day';

/** The layers of the calendar; each can be switched off on its own. */
export type CalendarLayers = { events: boolean; cards: boolean };

/** The form the calendar takes its times in: the wall clock, without a zone. */
export const CLOCK = 'YYYY-MM-DD HH:mm:ss';

/** The color of the cards on the calendar: plain, next to the events with their colors. */
export const CARD_COLOR = 'gray';

type EntryPayload = { kind: 'event'; event: Event } | { kind: 'card'; card: Card };

/** An event or a card as the calendar shows it: one bar on the grid. */
export type CalendarEntry = ScheduleEventData<EntryPayload>;

// The calendar hands back what it was given as a plain event; the payload says which kind it is.
function payloadOf(entry: ScheduleEventData): EntryPayload | null {
  const payload = entry.payload as Partial<EntryPayload> | undefined;
  return payload?.kind === 'event' || payload?.kind === 'card' ? (payload as EntryPayload) : null;
}

/** An instant of the API in the form the calendar takes it: on the clock of the zone. */
export function toClock(instant: string, zone: string): string {
  return inZone(instant, zone).format(CLOCK);
}

const midnight = (day: dayjs.ConfigType) => dayjs(day).startOf('day').format(CLOCK);

/**
 * The days a view shows, with a week of margin on each side: the grid carries
 * the days of the neighbouring weeks too, and a step there must not wait for
 * the server. The week starts on Monday, whatever the language. A day begins
 * and ends on the clock of the zone.
 */
export function calendarRange(view: CalendarView, date: string, zone: string) {
  const day = dayjs(date);
  const monday = (of: dayjs.Dayjs) => of.subtract((of.day() + 6) % 7, 'day');
  // A month is shown in whole weeks: from the Monday before its first day to the Sunday after its last one.
  const from = view === 'month' ? monday(day.startOf('month')) : view === 'week' ? monday(day) : day.startOf('day');
  const to = view === 'month' ? monday(day.endOf('month')).add(6, 'day').endOf('day') : view === 'week' ? monday(day).add(6, 'day').endOf('day') : day.endOf('day');
  const first = from.subtract(7, 'day').startOf('day');
  const last = to.add(7, 'day').startOf('day');
  return {
    from: instantOf(first, zone).format(),
    // The end is exclusive.
    to: instantOf(last.add(1, 'day'), zone).format(),
    from_date: first.format('YYYY-MM-DD'),
    to_date: last.format('YYYY-MM-DD'),
  };
}

/** The event for the calendar: whole days when it is all-day, otherwise by the clock of the zone. */
export function eventEntry(event: Event, zone: string): CalendarEntry {
  // The API names the last day of an all-day event; the calendar wants the first one after it.
  const end = event.all_day ? dayjs(event.end_at).add(1, 'day').startOf('day') : dayjs(event.end_at);
  return {
    id: `event-${event.id}`,
    title: event.title,
    start: event.all_day ? midnight(event.start_at) : toClock(event.start_at, zone),
    end: event.all_day ? end.format(CLOCK) : toClock(event.end_at, zone),
    color: event.color || 'blue',
    payload: { kind: 'event', event },
  };
}

/** How long a card with a time is on the calendar when nothing says how long it takes. */
const CARD_HOUR = 1;

/**
 * The places of a card on the calendar. Without times it lasts whole days,
 * from the day it starts to the day it is due. A time makes it an hour long at
 * that time, and a card that has a time to start and a time to be due stands at
 * both of them.
 */
export function cardEntries(card: Card): CalendarEntry[] {
  const entry = (place: string, start: dayjs.Dayjs, end: dayjs.Dayjs): CalendarEntry => ({
    id: `card-${card.id}-${place}`,
    title: card.title,
    start: start.format(CLOCK),
    end: end.format(CLOCK),
    color: CARD_COLOR,
    payload: { kind: 'card', card },
  });
  const at = (date: string, time: string) => dayjs(`${date} ${time}`);

  if (card.due_date && card.due_time) {
    const due = at(card.due_date, card.due_time);
    const entries = [entry('due', due, due.add(CARD_HOUR, 'hour'))];
    // A card with a time to start as well stands at both, unless both are the same moment.
    const sameMoment = card.start_date === card.due_date && card.start_time === card.due_time;
    if (card.start_date && card.start_time && !sameMoment) {
      const begin = at(card.start_date, card.start_time);
      entries.unshift(entry('start', begin, begin.add(CARD_HOUR, 'hour')));
    }
    return entries;
  }
  // Without a day to be due the card stands on the day it starts, alone.
  if (!card.due_date) {
    if (!card.start_date) return [];
    const begin = card.start_time ? at(card.start_date, card.start_time) : dayjs(card.start_date).startOf('day');
    return [entry('start', begin, card.start_time ? begin.add(CARD_HOUR, 'hour') : begin.add(1, 'day').startOf('day'))];
  }
  // Otherwise it lasts whole days, from the day it starts to the day it is due.
  return [entry('span', dayjs(card.start_date || card.due_date).startOf('day'), dayjs(card.due_date).add(1, 'day').startOf('day'))];
}

/** Everything the calendar shows for the layers that are on. */
export function calendarEntries(data: CalendarData | undefined, layers: CalendarLayers, zone: string): CalendarEntry[] {
  if (!data) return [];
  return [
    ...(layers.events ? data.events.map((event) => eventEntry(event, zone)) : []),
    ...(layers.cards ? data.cards.flatMap(cardEntries) : []),
  ];
}

/** The card an entry stands for, or null when it is an event. */
export function cardOf(entry: ScheduleEventData): Card | null {
  const payload = payloadOf(entry);
  return payload?.kind === 'card' ? payload.card : null;
}

/** The event an entry stands for, or null when it is a card. */
export function eventOf(entry: ScheduleEventData): Event | null {
  const payload = payloadOf(entry);
  return payload?.kind === 'event' ? payload.event : null;
}

/** True when the entry lasts whole days, one or more, as the calendar sees it. */
export function isAllDay(entry: ScheduleEventData): boolean {
  return isAllDayEvent({ event: entry, date: entry.start }) || isMultidayEvent(entry);
}
