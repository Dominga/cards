import dayjs from 'dayjs';
import type { TFunction } from 'i18next';

/** The days of the week the way a rule names them, from Monday. */
export const WEEKDAYS = ['MO', 'TU', 'WE', 'TH', 'FR', 'SA', 'SU'] as const;
export type Weekday = (typeof WEEKDAYS)[number];

export const FREQUENCIES = ['DAILY', 'WEEKLY', 'MONTHLY', 'YEARLY'] as const;
export type Frequency = (typeof FREQUENCIES)[number];

/** How a card repeats: every so many days, weeks, months or years. A weekly one may name the days of the week. */
export type Repeat = {
  freq: Frequency;
  interval: number;
  days: Weekday[];
};

/** The unit of a rule, short enough to follow a number. */
export const unitKeys = {
  DAILY: 'card.repeat.unit.daily',
  WEEKLY: 'card.repeat.unit.weekly',
  MONTHLY: 'card.repeat.unit.monthly',
  YEARLY: 'card.repeat.unit.yearly',
} as const;

/**
 * Reads the rule of a card: null when it does not repeat, or repeats by a rule
 * this app does not write.
 */
export function readRepeat(rule: string): Repeat | null {
  const repeat: Repeat = { freq: 'DAILY', interval: 1, days: [] };
  let found = false;
  for (const part of rule.replace(/^RRULE:/, '').split(';')) {
    const [key, value] = part.split('=');
    if (value === undefined) return null;
    if (key === 'FREQ') {
      // Once is what makes it a rule; twice is not one of this app.
      if (found || !(FREQUENCIES as readonly string[]).includes(value)) return null;
      found = true;
      repeat.freq = value as Frequency;
    } else if (key === 'INTERVAL') {
      if (!/^\d+$/.test(value) || Number(value) < 1 || Number(value) > 365) return null;
      repeat.interval = Number(value);
    } else if (key === 'BYDAY') {
      const days = value.split(',');
      if (repeat.freq !== 'WEEKLY' || days.some((day) => !(WEEKDAYS as readonly string[]).includes(day))) return null;
      repeat.days = days as Weekday[];
    } else {
      return null;
    }
  }
  // FREQ is what makes it a rule at all.
  return found ? repeat : null;
}

/** Writes the rule the way the server keeps it. */
export function writeRepeat(repeat: Repeat): string {
  const parts = [`FREQ=${repeat.freq}`];
  if (repeat.interval > 1) parts.push(`INTERVAL=${repeat.interval}`);
  // A weekly rule without days falls on the day of the week of the card itself.
  if (repeat.freq === 'WEEKLY' && repeat.days.length > 0) parts.push(`BYDAY=${repeat.days.join(',')}`);
  return parts.join(';');
}

/** The day of the week a date falls on; null without a date. */
export function weekdayOf(date: string): Weekday | null {
  if (!date || !dayjs(date).isValid()) return null;
  return WEEKDAYS[(dayjs(date).day() + 6) % 7];
}

/** The days a weekly rule falls on. One that names none falls on the day of the card. */
export function daysOf(repeat: Repeat, card: { start_date: string; due_date: string }): Weekday[] {
  if (repeat.freq !== 'WEEKLY') return [];
  if (repeat.days.length > 0) return repeat.days;
  const own = weekdayOf(card.due_date || card.start_date);
  return own ? [own] : [];
}

/** The same rule with a day of the week turned on or off, the days in the order of the week. */
export function toggleDay(repeat: Repeat, day: Weekday): Repeat {
  const days = repeat.days.includes(day) ? repeat.days.filter((d) => d !== day) : [...repeat.days, day];
  return { ...repeat, days: WEEKDAYS.filter((d) => days.includes(d)) };
}

/** The repeat in a few words, for a card on the board. */
export function repeatLabel(t: TFunction, repeat: Repeat): string {
  const name = repeat.freq.toLowerCase() as Lowercase<Frequency>;
  if (repeat.interval === 1) return t(`card.repeat.short.${name}`);
  return t('card.repeat.short.every', { count: repeat.interval, unit: t(unitKeys[repeat.freq]) });
}
