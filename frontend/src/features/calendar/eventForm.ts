import dayjs from 'dayjs';

import type { Event, EventChanges, Visibility } from '@/shared/api/types';

/** The event window as the form shows it: days and times apart, in the local clock. */
export type EventFormValues = {
  title: string;
  allDay: boolean;
  startDate: string;
  startTime: string;
  endDate: string;
  endTime: string;
  location: string;
  notes: string;
  color: string;
  /** Minutes before the event; empty for no reminder. */
  reminder: string;
  visibility: Visibility;
  members: string[];
};

/** How many minutes before an event a reminder can be set to. */
export const reminderChoices = [10, 30, 60, 120, 1440, 2880, 10080] as const;

/** The times a whole-day event starts from when it is given a time. */
const DEFAULT_START = '09:00';
const DEFAULT_END = '10:00';

/** The event as the form shows it. */
export function eventValues(event: Event): EventFormValues {
  const start = dayjs(event.start_at);
  const end = dayjs(event.end_at);
  return {
    title: event.title,
    allDay: event.all_day,
    startDate: event.all_day ? event.start_at : start.format('YYYY-MM-DD'),
    startTime: event.all_day ? DEFAULT_START : start.format('HH:mm'),
    endDate: event.all_day ? event.end_at : end.format('YYYY-MM-DD'),
    endTime: event.all_day ? DEFAULT_END : end.format('HH:mm'),
    location: event.location,
    notes: event.notes,
    color: event.color,
    reminder: event.reminder_minutes === null ? '' : String(event.reminder_minutes),
    visibility: event.visibility,
    members: event.members.map((member) => String(member.id)),
  };
}

/** A new event: the whole day given, or an hour from the time given. */
export function newEventValues(day: string, time?: string): EventFormValues {
  const start = dayjs(time ? `${day} ${time}` : day);
  return {
    title: '',
    allDay: !time,
    startDate: start.format('YYYY-MM-DD'),
    // A whole day has no time; these are for when it is given one.
    startTime: time ? start.format('HH:mm') : DEFAULT_START,
    endDate: start.format('YYYY-MM-DD'),
    endTime: time ? start.add(1, 'hour').format('HH:mm') : DEFAULT_END,
    location: '',
    notes: '',
    color: '',
    reminder: '',
    visibility: 'all',
    members: [],
  };
}

/** What the form sends to the server. */
export function eventChanges(values: EventFormValues): EventChanges {
  return {
    title: values.title.trim(),
    all_day: values.allDay,
    // An all-day event sends its days; one with a time sends instants of the local clock.
    start_at: values.allDay ? values.startDate : dayjs(`${values.startDate} ${values.startTime}`).format(),
    end_at: values.allDay ? values.endDate : dayjs(`${values.endDate} ${values.endTime}`).format(),
    notes: values.notes.trim(),
    location: values.location.trim(),
    color: values.color,
    reminder_minutes: values.reminder ? Number(values.reminder) : null,
    visibility: values.visibility,
    member_ids: values.members.map(Number),
  };
}

/** True when the event would end before it has started. */
export function endsTooEarly(values: EventFormValues): boolean {
  if (!values.startDate || !values.endDate) return false;
  const start = values.allDay ? values.startDate : dayjs(`${values.startDate} ${values.startTime}`).valueOf();
  const end = values.allDay ? values.endDate : dayjs(`${values.endDate} ${values.endTime}`).valueOf();
  return values.allDay ? end < start : end <= start;
}
