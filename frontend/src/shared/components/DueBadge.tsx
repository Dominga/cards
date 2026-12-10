import { Badge } from '@mantine/core';
import { IconClock } from '@tabler/icons-react';
import dayjs from 'dayjs';
import { useTranslation } from 'react-i18next';

import { useZone } from '@/shared/api/queries';
import { inZone } from '@/shared/lib/zone';

type Props = {
  /** YYYY-MM-DD */
  date: string;
  /** HH:MM, when the card is due at a certain time */
  time?: string;
  done?: boolean;
};

/** When a card is due: today and tomorrow in words, the day otherwise; red once overdue. */
export function DueBadge({ date, time, done }: Props) {
  const { t, i18n } = useTranslation();
  // Today is counted where the account is, not where the browser happens to be.
  const today = inZone(dayjs(), useZone()).startOf('day');
  const day = dayjs(date);

  let label: string;
  if (done) label = day.locale(i18n.language).format('D MMM');
  else if (day.isSame(today, 'day')) label = t('due.today');
  else if (day.isSame(today.add(1, 'day'), 'day')) label = t('due.tomorrow');
  else label = day.locale(i18n.language).format(day.isSame(today, 'year') ? 'D MMM' : 'D MMM YYYY');

  const overdue = !done && day.isBefore(today, 'day');
  const color = done ? 'gray' : overdue ? 'red' : day.isSame(today, 'day') ? 'blue' : day.isBefore(today.add(3, 'day'), 'day') ? 'yellow' : 'gray';

  return (
    <Badge
      variant="light"
      color={color}
      leftSection={<IconClock size={12} />}
      styles={{ root: { textTransform: 'none' }, section: { marginRight: 4 } }}
    >
      {time ? `${label} ${time}` : label}
    </Badge>
  );
}
