import { Badge } from '@mantine/core';
import { IconRepeat } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';

import { readRepeat, repeatLabel } from '@/shared/lib/repeat';

type Props = {
  /** The rule of the card as the server keeps it. */
  rule: string;
};

/** That a card comes back, and how often. The words go to assistive technology and to the tip of a pointer. */
export function RepeatBadge({ rule }: Props) {
  const { t } = useTranslation();
  const repeat = readRepeat(rule);
  const label = repeat ? repeatLabel(t, repeat) : rule;
  return (
    <Badge
      variant="light"
      color="gray"
      role="img"
      aria-label={label}
      title={label}
      styles={{ root: { width: 22, height: 22, padding: 0 } }}
    >
      <IconRepeat size={13} />
    </Badge>
  );
}
