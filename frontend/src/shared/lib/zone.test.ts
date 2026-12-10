import dayjs from 'dayjs';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { browserZone, inZone, instantOf, todayIn, zoneNames } from './zone';

// Yekaterinburg is five hours ahead of Greenwich all year: no change of the clocks to mind.
const fixed = 'Asia/Yekaterinburg';

// The evening of the tenth of December by Greenwich.
const evening = Date.UTC(2026, 11, 10, 20, 0, 0);

afterEach(() => {
  vi.useRealTimers();
});

describe('a moment on the clock of a zone', () => {
  it('shows the hands of the zone, and the next day when the zone is ahead', () => {
    expect(inZone('2026-12-12T16:00:00Z', fixed).format('YYYY-MM-DD HH:mm:ss')).toBe('2026-12-12 21:00:00');
    expect(inZone('2026-12-12T22:30:00Z', fixed).format('YYYY-MM-DD HH:mm')).toBe('2026-12-13 03:30');
  });

  it('follows the changes of the clocks of the zone', () => {
    // Berlin goes over to summer time on 29 March 2026.
    expect(inZone('2026-03-27T12:00:00Z', 'Europe/Berlin').format('HH:mm')).toBe('13:00');
    expect(inZone('2026-03-29T12:00:00Z', 'Europe/Berlin').format('HH:mm')).toBe('14:00');
    expect(inZone('2026-03-29T01:30:00Z', 'Europe/Berlin').format('HH:mm')).toBe('03:30');
  });

  it('shows what the browser shows for its own zone', () => {
    const instant = '2026-12-12T16:00:00Z';
    expect(inZone(instant, browserZone()).format('YYYY-MM-DD HH:mm:ss')).toBe(dayjs(instant).format('YYYY-MM-DD HH:mm:ss'));
  });

  it('goes there and back', () => {
    expect(inZone(instantOf('2026-12-12 19:00', fixed), fixed).format('YYYY-MM-DD HH:mm')).toBe('2026-12-12 19:00');
  });
});

describe('the moment the clock of a zone names', () => {
  it('is the hands moved back by the offset of the zone', () => {
    expect(instantOf('2026-12-12 19:00', fixed).toISOString()).toBe('2026-12-12T14:00:00.000Z');
    expect(instantOf(dayjs('2026-12-13 03:30'), fixed).toISOString()).toBe('2026-12-12T22:30:00.000Z');
  });

  it('takes the clock the zone has on that day', () => {
    expect(instantOf('2026-03-27 09:00', 'Europe/Berlin').toISOString()).toBe('2026-03-27T08:00:00.000Z');
    expect(instantOf('2026-03-30 09:00', 'Europe/Berlin').toISOString()).toBe('2026-03-30T07:00:00.000Z');
  });

  it('is the moment the browser names for its own zone', () => {
    expect(instantOf('2026-06-10 10:30', browserZone()).valueOf()).toBe(dayjs('2026-06-10 10:30').valueOf());
  });

  it('takes the first of the two moments of the hour a zone puts its clocks back', () => {
    // On 25 October 2026 the clocks of Berlin go from three to two.
    expect(instantOf('2026-10-25 02:30', 'Europe/Berlin').toISOString()).toBe('2026-10-25T00:30:00.000Z');
  });

  it('reads the hour a zone skips with the clock it had before the change', () => {
    // On 29 March 2026 the clocks of Berlin go from two to three.
    expect(instantOf('2026-03-29 02:30', 'Europe/Berlin').toISOString()).toBe('2026-03-29T01:30:00.000Z');
  });
});

describe('today', () => {
  it('is counted where the zone is, on the clock the test gave', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(evening));
    // Kiritimati is first to see a day, Baker Island last.
    expect(todayIn('Pacific/Kiritimati')).toBe('2026-12-11');
    expect(todayIn('Etc/GMT+12')).toBe('2026-12-10');
  });
});

describe('the names of the zones', () => {
  it('are the ones the browser knows', () => {
    const names = zoneNames();
    expect(names).toContain('Europe/Moscow');
    expect(names).toContain(browserZone());
    expect(names).toContain('UTC');
  });
});
