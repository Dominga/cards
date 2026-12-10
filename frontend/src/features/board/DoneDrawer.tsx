import { ActionIcon, Box, Drawer, Group, Stack, Text } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { IconArrowBackUp } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';

import { useSetCardDone } from '@/shared/api/boardQueries';
import type { BoardList, Card } from '@/shared/api/types';
import { DueBadge } from '@/shared/components/DueBadge';
import { MemberAvatars } from '@/shared/components/MemberAvatars';
import { RepeatBadge } from '@/shared/components/RepeatBadge';
import { reportError } from '@/shared/lib/report';

import classes from './DoneDrawer.module.css';
import { useBoardActions } from './boardContext';

type Props = {
  opened: boolean;
  onClose: () => void;
  done: Card[];
  lists: BoardList[];
};

/** The completed cards of the board, by the list each was done in. */
export function DoneDrawer({ opened, onClose, done, lists }: Props) {
  const { openCard } = useBoardActions();
  const { t } = useTranslation();
  // From the bottom on a phone: there is no room beside a full-screen board.
  const narrow = useMediaQuery('(max-width: 48rem)');

  const grouped = lists
    .map((list) => ({ list, cards: done.filter((card) => card.list_id === list.id) }))
    .filter((group) => group.cards.length > 0);

  return (
    <Drawer
      opened={opened}
      onClose={onClose}
      title={t('board.doneTitle')}
      position={narrow ? 'bottom' : 'right'}
      size="md"
      closeButtonProps={{ 'aria-label': t('common.close') }}
    >
      {done.length === 0 ? (
        <Text c="dimmed">{t('board.doneEmpty')}</Text>
      ) : (
        grouped.map(({ list, cards }) => (
          <Box key={list.id} mb="md">
            <Text fw={600} size="sm" mb={6}>
              {list.name}
            </Text>
            <Stack gap={6}>
              {cards.map((card) => (
                <DoneRow key={card.id} card={card} onOpen={() => { onClose(); openCard(card.id); }} />
              ))}
            </Stack>
          </Box>
        ))
      )}
    </Drawer>
  );
}

type RowProps = {
  card: Card;
  onOpen: () => void;
};

/** A completed card: open it, or send it back to the board. */
function DoneRow({ card, onOpen }: RowProps) {
  const { boardId } = useBoardActions();
  const { t } = useTranslation();
  const setDone = useSetCardDone(boardId, card.id);

  return (
    <div className={classes.doneRow}>
      <div
        className={classes.doneText}
        role="button"
        tabIndex={0}
        onClick={onOpen}
        onKeyDown={(event) => {
          if (event.key === 'Enter') onOpen();
        }}
      >
        <Text size="sm" c="dimmed" lineClamp={2}>
          {card.title}
        </Text>
        {(card.due_date || card.recurrence || card.members.length > 0) && (
          <Group gap={6} mt={6}>
            {/* Sending a repeating card back takes the card made for the next time off the board. */}
            {card.recurrence && <RepeatBadge rule={card.recurrence} />}
            {card.due_date && <DueBadge date={card.due_date} time={card.due_time || undefined} done />}
            <MemberAvatars users={card.members} max={3} />
          </Group>
        )}
      </div>
      <ActionIcon
        variant="subtle"
        color="gray"
        aria-label={t('card.reopen')}
        loading={setDone.isPending}
        onClick={() => setDone.mutate(false, { onError: reportError })}
      >
        <IconArrowBackUp size={16} />
      </ActionIcon>
    </div>
  );
}
