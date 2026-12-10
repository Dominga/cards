// Small wrappers over localStorage: in private mode or without consent the
// storage throws, and a remembered preference is never worth a crash.

import type { CalendarLayers } from './calendar';

const LOCALE_KEY = 'cards.locale';

function read(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string): void {
  try {
    window.localStorage.setItem(key, value);
  } catch {
    // Forgetting the value is the acceptable outcome.
  }
}

export function readStoredLocale(): string | null {
  return read(LOCALE_KEY);
}

export function storeLocale(locale: string): void {
  write(LOCALE_KEY, locale);
}

const LAYERS_KEY = 'cards.calendarLayers';

/** The layers of the calendar as they were left, or all of them. */
export function readStoredLayers(): CalendarLayers {
  try {
    const stored = JSON.parse(read(LAYERS_KEY) ?? 'null') as Partial<CalendarLayers> | null;
    return { events: stored?.events ?? true, cards: stored?.cards ?? true };
  } catch {
    return { events: true, cards: true };
  }
}

export function storeLayers(layers: CalendarLayers): void {
  try {
    write(LAYERS_KEY, JSON.stringify(layers));
  } catch {
    // Forgetting the value is the acceptable outcome.
  }
}
