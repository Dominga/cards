import { Badge } from '@mantine/core';
import { IconBellCheck } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';

/** That a card stands among the reminders of a calendar whatever day it has. The words go to assistive technology and to the tip of a pointer. */
export function ReminderBadge() {
  const { t } = useTranslation();
  const label = t('card.reminders.badge');
  return (
    <Badge
      variant="light"
      color="gray"
      role="img"
      aria-label={label}
      title={label}
      styles={{ root: { width: 22, height: 22, padding: 0 } }}
    >
      <IconBellCheck size={13} />
    </Badge>
  );
}
