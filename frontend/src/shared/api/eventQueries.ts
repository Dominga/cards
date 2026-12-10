import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query';

import { del, get, patch, post } from './client';
import type { CalendarData, Event, EventChanges } from './types';

// The calendar polls in the background so that changes made on another device appear by themselves.
const POLL = 30_000;

/** The bounds of GET /calendar: the days it shows, and the instants at which they begin and end, to being exclusive. */
export type CalendarRange = {
  from: string;
  to: string;
  from_date: string;
  to_date: string;
};

/** What the calendar shows over a span of days. */
export function useCalendar(range: CalendarRange) {
  return useQuery({
    queryKey: ['calendar', range.from_date, range.to_date],
    queryFn: () => get<CalendarData>(`/calendar?${new URLSearchParams(range)}`),
    staleTime: 10_000,
    refetchInterval: POLL,
  });
}

/** One event, for the window it is opened in. */
export function useEvent(id: number | null) {
  return useQuery({
    queryKey: ['event', id],
    queryFn: () => get<Event>(`/events/${id}`),
    enabled: id !== null,
  });
}

function refreshCalendar(client: QueryClient) {
  client.invalidateQueries({ queryKey: ['calendar'] });
}

export function useCreateEvent() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (changes: EventChanges) => post<Event>('/events', changes),
    onSuccess: (event) => {
      client.setQueryData(['event', event.id], event);
      refreshCalendar(client);
    },
  });
}

/** Saves the whole event window. The version it is based on is read when the change leaves. */
export function useUpdateEvent(id: number) {
  const client = useQueryClient();
  return useMutation({
    // Changes to one event wait for each other, so that each is based on what the previous one left.
    scope: { id: `event-${id}` },
    mutationFn: (changes: EventChanges) => {
      const version = client.getQueryData<Event>(['event', id])?.version;
      return patch<Event | void>(`/events/${id}`, version === undefined ? changes : { ...changes, version });
    },
    onSuccess: (event) => {
      // No event comes back when the change cut the user off from it.
      if (event) client.setQueryData(['event', id], event);
      refreshCalendar(client);
    },
  });
}

export function useDeleteEvent(id: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: () => del<void>(`/events/${id}`),
    onSuccess: () => {
      client.removeQueries({ queryKey: ['event', id] });
      refreshCalendar(client);
    },
  });
}
