import dayjs from 'dayjs';
import { describe, expect, it } from 'vitest';

import { party, trip } from '@/test/calendar';

import { endsTooEarly, eventChanges, eventValues, newEventValues } from './eventForm';

/** The local clock as the API takes it: an instant with the zone of the one asking. */
const instant = (value: string) => dayjs(value).format();

describe('the event form', () => {
  it('starts a new event on the whole day given', () => {
    expect(newEventValues('2026-12-12')).toMatchObject({
      allDay: true,
      startDate: '2026-12-12',
      endDate: '2026-12-12',
      startTime: '09:00',
      endTime: '10:00',
      visibility: 'all',
      reminder: '',
    });
  });

  it('starts a new event an hour long from the time given', () => {
    expect(newEventValues('2026-12-12', '19:00')).toMatchObject({ allDay: false, startTime: '19:00', endTime: '20:00' });
  });

  it('shows an event by the local clock', () => {
    const values = eventValues(party);
    expect(values).toMatchObject({
      allDay: false,
      startDate: dayjs(party.start_at).format('YYYY-MM-DD'),
      startTime: dayjs(party.start_at).format('HH:mm'),
      endTime: dayjs(party.end_at).format('HH:mm'),
      reminder: '60',
      members: [],
      visibility: 'all',
    });
  });

  it('keeps the days of an all-day event as they are', () => {
    expect(eventValues(trip)).toMatchObject({ allDay: true, startDate: '2026-12-24', endDate: '2026-12-30', reminder: '' });
  });

  it('sends whole days for an all-day event and instants otherwise', () => {
    const whole = eventChanges(newEventValues('2026-12-12'));
    expect(whole).toMatchObject({ start_at: '2026-12-12', end_at: '2026-12-12', all_day: true, reminder_minutes: null, member_ids: [] });
    const timed = eventChanges(newEventValues('2026-12-12', '19:00'));
    expect(timed).toMatchObject({ all_day: false, start_at: instant('2026-12-12 19:00'), end_at: instant('2026-12-12 20:00') });
  });

  it('takes the spaces off the texts and the reminder as minutes', () => {
    const changes = eventChanges({ ...newEventValues('2026-12-12'), title: '  Вечер ', location: ' Дом ', reminder: '1440' });
    expect(changes).toMatchObject({ title: 'Вечер', location: 'Дом', reminder_minutes: 1440 });
  });

  it('sees when the end comes before the start', () => {
    const day = newEventValues('2026-12-12');
    expect(endsTooEarly(day)).toBe(false);
    expect(endsTooEarly({ ...day, endDate: '2026-12-11' })).toBe(true);
    // An event with a time has to end after it starts; the same moment is nothing.
    const timed = newEventValues('2026-12-12', '19:00');
    expect(endsTooEarly({ ...timed, endTime: '19:00' })).toBe(true);
    expect(endsTooEarly({ ...timed, endDate: '2026-12-11' })).toBe(true);
    expect(endsTooEarly(timed)).toBe(false);
  });
});
