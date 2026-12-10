import i18next from 'i18next';
import { describe, expect, it } from 'vitest';

import en from '@/locales/en.json';

import { daysOf, readRepeat, repeatLabel, toggleDay, weekdayOf, writeRepeat } from './repeat';

// The English dictionary says the texts, as it does in the app.
const i18n = i18next.createInstance();
await i18n.init({ lng: 'en', resources: { en: { translation: en } } });
const t = i18n.t;

describe('the repeat of a card', () => {
  it('reads the rules the server keeps and writes them the same way', () => {
    const rules = [
      'FREQ=DAILY',
      'FREQ=DAILY;INTERVAL=3',
      'FREQ=WEEKLY',
      'FREQ=WEEKLY;INTERVAL=2;BYDAY=TU,TH',
      'FREQ=MONTHLY',
      'FREQ=MONTHLY;INTERVAL=6',
      'FREQ=YEARLY',
    ];
    for (const rule of rules) {
      const repeat = readRepeat(rule);
      expect(repeat, rule).not.toBeNull();
      expect(writeRepeat(repeat!), rule).toBe(rule);
    }
    expect(readRepeat('FREQ=WEEKLY;BYDAY=FR,MO')).toEqual({ freq: 'WEEKLY', interval: 1, days: ['FR', 'MO'] });
  });

  it('does not know a card that does not repeat, or one that repeats otherwise', () => {
    for (const rule of ['', 'every week', 'FREQ=HOURLY', 'FREQ=DAILY;COUNT=5', 'FREQ=MONTHLY;BYDAY=1MO', 'FREQ=DAILY;INTERVAL=0', 'FREQ=DAILY;INTERVAL=', 'FREQ=WEEKLY;BYDAY=XX', 'FREQ', 'FREQ=DAILY;FREQ=WEEKLY']) {
      expect(readRepeat(rule), rule).toBeNull();
    }
  });

  it('falls on the day of the week of the card unless it names its own days', () => {
    const weekly = readRepeat('FREQ=WEEKLY')!;
    // 2026-12-10 is a Thursday.
    expect(daysOf(weekly, { start_date: '', due_date: '2026-12-10' })).toEqual(['TH']);
    // Without a day to count from it starts on the start of the card.
    expect(daysOf(weekly, { start_date: '2026-12-07', due_date: '' })).toEqual(['MO']);
    // With both set, the due day is the one the rule counts from.
    expect(daysOf(weekly, { start_date: '2026-12-07', due_date: '2026-12-12' })).toEqual(['SA']);
    expect(daysOf(weekly, { start_date: '', due_date: '' })).toEqual([]);
    expect(daysOf(weekly, { start_date: '2026-12-10', due_date: '2026-12-10' })).toEqual(['TH']);
    expect(daysOf(readRepeat('FREQ=WEEKLY;BYDAY=TU')!, { start_date: '2026-12-10', due_date: '2026-12-10' })).toEqual(['TU']);
    expect(daysOf(readRepeat('FREQ=DAILY')!, { start_date: '2026-12-10', due_date: '' })).toEqual([]);
  });

  it('turns days of the week on and off, in the order of the week', () => {
    const weekly = readRepeat('FREQ=WEEKLY')!;
    expect(writeRepeat(toggleDay(weekly, 'WE'))).toBe('FREQ=WEEKLY;BYDAY=WE');
    expect(writeRepeat(toggleDay(toggleDay(weekly, 'WE'), 'MO'))).toBe('FREQ=WEEKLY;BYDAY=MO,WE');
    // The last day off leaves a rule that follows the day of the card.
    expect(writeRepeat(toggleDay(toggleDay(weekly, 'WE'), 'WE'))).toBe('FREQ=WEEKLY');
  });

  it('knows the day of the week of a date, Monday first', () => {
    expect(weekdayOf('2026-12-14')).toBe('MO');
    expect(weekdayOf('2026-12-13')).toBe('SU');
    expect(weekdayOf('')).toBeNull();
    expect(weekdayOf('not a day')).toBeNull();
  });

  it('is named in a few words', () => {
    expect(repeatLabel(t, readRepeat('FREQ=DAILY')!)).toBe('Daily');
    expect(repeatLabel(t, readRepeat('FREQ=WEEKLY')!)).toBe('Weekly');
    expect(repeatLabel(t, readRepeat('FREQ=MONTHLY')!)).toBe('Monthly');
    expect(repeatLabel(t, readRepeat('FREQ=YEARLY')!)).toBe('Yearly');
    expect(repeatLabel(t, readRepeat('FREQ=WEEKLY;INTERVAL=2')!)).toBe('Every 2 weeks');
    expect(repeatLabel(t, readRepeat('FREQ=MONTHLY;INTERVAL=3')!)).toBe('Every 3 months');
  });
});
