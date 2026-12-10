import { lazy } from 'react';

// The board and the calendar carry a library of their own, the largest of the
// app. They come in a piece of their own, when their address is opened, and the
// first page does not wait for them.
export const BoardPage = lazy(() =>
  import('@/features/board/BoardPage').then((page) => ({ default: page.BoardPage })),
);

export const CalendarPage = lazy(() =>
  import('@/features/calendar/CalendarPage').then((page) => ({ default: page.CalendarPage })),
);
