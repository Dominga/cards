import { Button, Group, NumberInput, Select, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useTranslation } from 'react-i18next';

import type { CardChange } from '@/shared/api/boardQueries';
import type { Card } from '@/shared/api/types';
import { FREQUENCIES, WEEKDAYS, daysOf, readRepeat, toggleDay, unitKeys, writeRepeat, type Frequency, type Repeat } from '@/shared/lib/repeat';

type Props = {
  card: Card;
  disabled?: boolean;
  save: (change: CardChange) => void;
};

/** The choice of the list that means the card does not repeat. */
const NONE = 'NONE';

/** The longest gap a card can ask for, in the units of its rule. */
const MAX_INTERVAL = 365;

const frequencyKeys = {
  DAILY: 'card.repeat.frequencies.DAILY',
  WEEKLY: 'card.repeat.frequencies.WEEKLY',
  MONTHLY: 'card.repeat.frequencies.MONTHLY',
  YEARLY: 'card.repeat.frequencies.YEARLY',
} as const;

const weekdayKeys = {
  MO: 'card.repeat.weekday.MO',
  TU: 'card.repeat.weekday.TU',
  WE: 'card.repeat.weekday.WE',
  TH: 'card.repeat.weekday.TH',
  FR: 'card.repeat.weekday.FR',
  SA: 'card.repeat.weekday.SA',
  SU: 'card.repeat.weekday.SU',
} as const;

const weekdayLongKeys = {
  MO: 'card.repeat.weekdayLong.MO',
  TU: 'card.repeat.weekdayLong.TU',
  WE: 'card.repeat.weekdayLong.WE',
  TH: 'card.repeat.weekdayLong.TH',
  FR: 'card.repeat.weekdayLong.FR',
  SA: 'card.repeat.weekdayLong.SA',
  SU: 'card.repeat.weekdayLong.SU',
} as const;

/** How the card repeats. Every change is saved as it is made. */
export function RepeatControl({ card, disabled = false, save }: Props) {
  const { t } = useTranslation();
  const repeat = readRepeat(card.recurrence);
  // A weekly rule that names no days falls on the day of the card: that day is shown as chosen.
  const days = repeat ? daysOf(repeat, card) : [];

  /** Asks for another rule. The days of a repeating card count from a date it has. */
  const set = (next: Repeat | null) => {
    if (next && !card.start_date && !card.due_date) {
      notifications.show({ message: t('card.repeat.needsDate'), color: 'red' });
      return;
    }
    save({ recurrence: next ? writeRepeat(next) : '' });
  };

  /** The interval is typed digit by digit and saved once the field is left. */
  const saveInterval = (value: number | string) => {
    if (!repeat) return;
    const interval = Math.min(MAX_INTERVAL, Math.max(1, Math.trunc(Number(value)) || 1));
    if (interval !== repeat.interval) set({ ...repeat, interval });
  };

  return (
    <Stack gap={6}>
      <Select
        label={t('card.repeat.label')}
        allowDeselect={false}
        disabled={disabled}
        data={[
          { value: NONE, label: t('card.repeat.none') },
          ...FREQUENCIES.map((freq) => ({ value: freq, label: t(frequencyKeys[freq]) })),
        ]}
        value={repeat?.freq ?? NONE}
        onChange={(value) => set(value && value !== NONE ? { freq: value as Frequency, interval: 1, days: [] } : null)}
      />
      {repeat && (
        <>
          <Group gap={6} wrap="nowrap">
            {/* The field starts over with every rule, so that it shows the interval of the card. */}
            <NumberInput
              key={card.recurrence}
              aria-label={t('card.repeat.interval')}
              size="xs"
              w="4.5rem"
              min={1}
              max={MAX_INTERVAL}
              allowDecimal={false}
              allowNegative={false}
              hideControls
              defaultValue={repeat.interval}
              disabled={disabled}
              onBlur={(event) => saveInterval(event.currentTarget.value)}
            />
            <Text size="sm" c="dimmed">
              {t(unitKeys[repeat.freq])}
            </Text>
          </Group>
          {repeat.freq === 'WEEKLY' && (
            <Group gap={4} wrap="nowrap">
              {WEEKDAYS.map((day) => {
                const on = days.includes(day);
                return (
                  <Button
                    key={day}
                    size="compact-xs"
                    variant={on ? 'light' : 'default'}
                    // The short name is read by those who see; the long one is the name of the button.
                    aria-pressed={on}
                    aria-label={t(weekdayLongKeys[day])}
                    disabled={disabled}
                    // The days shown are the ones toggled, so that the day of the card can stay on beside a new one.
                    onClick={() => set(toggleDay({ ...repeat, days }, day))}
                  >
                    {t(weekdayKeys[day])}
                  </Button>
                );
              })}
            </Group>
          )}
          <Text size="xs" c="dimmed">
            {t('card.repeat.hint')}
          </Text>
        </>
      )}
      {/* A rule written by something else stays as it is; the card keeps repeating by it. */}
      {!repeat && card.recurrence && <Text size="xs" c="dimmed">{t('card.repeat.foreign', { rule: card.recurrence })}</Text>}
    </Stack>
  );
}
