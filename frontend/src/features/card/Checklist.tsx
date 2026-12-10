import { ActionIcon, Checkbox, Group, Progress, Stack, Text, TextInput } from '@mantine/core';
import { IconX } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useAddItem, useDeleteItem, useUpdateItem } from '@/shared/api/boardQueries';
import type { Card, ChecklistItem } from '@/shared/api/types';
import { reportError } from '@/shared/lib/report';
import { useDraft } from '@/shared/lib/useDraft';

import classes from './CardModal.module.css';

type Props = {
  card: Card;
  boardId: number;
};

/** The checklist of a card: tick, rename, add and remove its items. */
export function Checklist({ card, boardId }: Props) {
  const { t } = useTranslation();
  const add = useAddItem(boardId, card.id);
  const [text, setText] = useState('');
  const items = card.checklist ?? [];
  const doneCount = items.filter((item) => item.checked).length;

  const submit = async () => {
    const value = text.trim();
    if (!value) return;
    setText('');
    try {
      await add.mutateAsync(value);
    } catch (err) {
      reportError(err);
      setText(value);
    }
  };

  return (
    <div>
      <Group justify="space-between" mb={items.length ? 6 : 4}>
        <Text fw={500}>{t('card.checklist')}</Text>
        {items.length > 0 && (
          <Text size="sm" c="dimmed">
            {doneCount}/{items.length}
          </Text>
        )}
      </Group>
      {items.length > 0 && (
        <Progress value={(doneCount / items.length) * 100} size="sm" radius="xl" mb="xs" transitionDuration={200} />
      )}
      <Stack gap={2}>
        {items.map((item) => (
          <ItemRow key={item.id} item={item} boardId={boardId} cardId={card.id} />
        ))}
      </Stack>
      <TextInput
        size="sm"
        variant="unstyled"
        className={classes.newItem}
        aria-label={t('card.addItem')}
        placeholder={t('card.addItem')}
        maxLength={500}
        value={text}
        onChange={(event) => setText(event.currentTarget.value)}
        onKeyDown={(event) => {
          if (event.key === 'Enter') {
            event.preventDefault();
            void submit();
          }
          if (event.key === 'Escape') setText('');
        }}
      />
    </div>
  );
}

type RowProps = {
  item: ChecklistItem;
  boardId: number;
  cardId: number;
};

function ItemRow({ item, boardId, cardId }: RowProps) {
  const { t } = useTranslation();
  const update = useUpdateItem(boardId, cardId);
  const remove = useDeleteItem(boardId, cardId);
  const text = useDraft(item.text);

  const commit = () => {
    text.onBlur();
    const next = text.draft.trim();
    // An item needs its text: an emptied one stays as it was.
    if (next && next !== item.text) update.mutate({ itemId: item.id, changes: { text: next } }, { onError: reportError });
    else text.setDraft(item.text);
  };

  return (
    <Group gap="xs" wrap="nowrap" className={classes.item}>
      <Checkbox
        size="sm"
        checked={item.checked}
        aria-label={item.text}
        onChange={(event) =>
          update.mutate({ itemId: item.id, changes: { checked: event.currentTarget.checked } }, { onError: reportError })
        }
      />
      <TextInput
        size="sm"
        variant="unstyled"
        className={classes.itemText}
        aria-label={item.text}
        value={text.draft}
        maxLength={500}
        styles={{ input: { textDecoration: item.checked ? 'line-through' : undefined, color: item.checked ? 'var(--mantine-color-dimmed)' : undefined } }}
        onChange={(event) => text.setDraft(event.currentTarget.value)}
        onFocus={text.onFocus}
        onBlur={commit}
        onKeyDown={(event) => {
          if (event.key === 'Enter') event.currentTarget.blur();
        }}
      />
      <ActionIcon
        variant="subtle"
        color="gray"
        size="sm"
        className={classes.removeItem}
        aria-label={t('common.delete')}
        onClick={() => remove.mutate(item.id, { onError: reportError })}
      >
        <IconX size={14} />
      </ActionIcon>
    </Group>
  );
}
