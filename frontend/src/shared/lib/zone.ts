import dayjs from 'dayjs';

/** What a wall clock shows: a day and the time on it, without a zone. */
type Hands = { year: number; month: number; day: number; hour: number; minute: number; second: number };

// One reader of the clock of a zone is made once: every moment goes through it.
const clocks = new Map<string, Intl.DateTimeFormat>();

function clockOf(zone: string): Intl.DateTimeFormat {
  let clock = clocks.get(zone);
  if (!clock) {
    clock = new Intl.DateTimeFormat('en-US', {
      timeZone: zone,
      hourCycle: 'h23',
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    });
    clocks.set(zone, clock);
  }
  return clock;
}

/** What the clock of a zone shows at a moment. */
function handsOf(ms: number, zone: string): Hands {
  const parts = clockOf(zone).formatToParts(new Date(ms));
  const take = (type: Intl.DateTimeFormatPartTypes) => Number(parts.find((part) => part.type === type)?.value);
  return { year: take('year'), month: take('month'), day: take('day'), hour: take('hour'), minute: take('minute'), second: take('second') };
}

/** The same hands, read as if Greenwich showed them: the moment, and the offset of the zone beside it. */
const read = (hands: Hands) => Date.UTC(hands.year, hands.month - 1, hands.day, hands.hour, hands.minute, hands.second);

/** The zone of the clock of the browser, as the tz database names it. */
export function browserZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
}

/**
 * Every zone an account may keep: the names the browser knows from the tz
 * database, with Greenwich and the zone of the browser among them, in order.
 */
export function zoneNames(): string[] {
  // The list leaves plain UTC out: it has links to it only. A browser too old to list the zones still knows its own.
  const known = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : [];
  return [...new Set([...known, 'UTC', browserZone()])].sort();
}

/**
 * A moment on the clock of a zone, carried by a dayjs on the clock of the
 * browser with the same hands: printed or taken apart, it shows the time of the
 * zone. It carries hands, not a moment: nothing sends it anywhere, and
 * `instantOf` is the way back. The hour the clock of the browser skips on the
 * day of its change cannot be carried; it shows as the hour after it.
 */
export function inZone(instant: dayjs.ConfigType, zone: string): dayjs.Dayjs {
  const hands = handsOf(dayjs(instant).valueOf(), zone);
  return dayjs(new Date(hands.year, hands.month - 1, hands.day, hands.hour, hands.minute, hands.second));
}

/** Today on the clock of a zone (YYYY-MM-DD). */
export function todayIn(zone: string): string {
  return inZone(dayjs(), zone).format('YYYY-MM-DD');
}

/**
 * The moment the clock of a zone names: what the server is sent. In the hour a
 * zone puts its clocks back, either moment may be meant; the first is taken.
 * The hour it skips names no moment: its hands are read with the clock the
 * zone had before the change.
 */
export function instantOf(clock: dayjs.ConfigType, zone: string): dayjs.Dayjs {
  const hands = dayjs(clock);
  const shown = Date.UTC(hands.year(), hands.month(), hands.date(), hands.hour(), hands.minute(), hands.second());
  // The hands are read as if Greenwich showed them, then moved by the offset of
  // the zone. The first look takes the offset of the day before, so that the
  // moment lands on the side of a change a person means; a change of the clocks
  // in between needs another look, and three settle it.
  let ms = shown - 24 * 60 * 60 * 1000;
  for (let look = 0; look < 3; look++) ms = shown - (read(handsOf(ms, zone)) - ms);
  return dayjs(ms);
}
