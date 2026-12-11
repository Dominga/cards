import { Draggable, Droppable } from '@hello-pangea/dnd';
import { ActionIcon, Badge, Button, Group, Menu, Stack, Text, TextInput } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import { IconDots, IconListCheck, IconPaperclip, IconPencil, IconPlus, IconTrash, IconX } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { danger } from '@/app/theme';
import { useCreateCard, useDeleteList, useRenameList } from '@/shared/api/boardQueries';
import type { BoardList, Card } from '@/shared/api/types';
import { Confirm } from '@/shared/components/Confirm';
import { DueBadge } from '@/shared/components/DueBadge';
import { ReminderBadge } from '@/shared/components/ReminderBadge';
import { MemberAvatars } from '@/shared/components/MemberAvatars';
import { RepeatBadge } from '@/shared/components/RepeatBadge';
import { reportError } from '@/shared/lib/report';

import classes from './BoardPage.module.css';
import { useBoardActions } from './boardContext';

/** One column of the board: its name, its cards and a way to add one. */
export function ListColumn({ list, index }: { list: BoardList; index: number }) {
  const { boardId } = useBoardActions();
  const { t } = useTranslation();
  const rename = useRenameList(boardId);
  const remove = useDeleteList(boardId);
  const [editing, { open: startRename, close: stopRename }] = useDisclosure(false);
  const [confirming, { open: openConfirm, close: closeConfirm }] = useDisclosure(false);
  const [name, setName] = useState(list.name);

  const commit = async () => {
    stopRename();
    const next = name.trim();
    if (!next || next === list.name) return;
    try {
      await rename.mutateAsync({ listId: list.id, name: next });
    } catch (err) {
      reportError(err);
    }
  };

  return (
    <Draggable draggableId={`list-${list.id}`} index={index}>
      {(provided, snapshot) => (
        <div
          ref={provided.innerRef}
          {...provided.draggableProps}
          className={classes.column}
          style={{
            ...provided.draggableProps.style,
            background: snapshot.isDragging ? 'var(--mantine-color-blue-light)' : undefined,
          }}
        >
          <div className={classes.columnHead}>
            {editing ? (
              <TextInput
                size="sm"
                className={classes.columnName}
                autoFocus
                maxLength={100}
                aria-label={t('board.listName')}
                value={name}
                onChange={(event) => setName(event.currentTarget.value)}
                onBlur={() => void commit()}
                onKeyDown={(event) => {
                  if (event.key === 'Enter') void commit();
                  if (event.key === 'Escape') {
                    setName(list.name);
                    stopRename();
                  }
                }}
              />
            ) : (
              <>
                {/* The name is the handle that drags the list; a click without a drag renames it. */}
                {/* It is a plain element on purpose: the library does not drag from a real button. */}
                <Text
                  size="sm"
                  fw={600}
                  lineClamp={1}
                  component="div"
                  className={classes.columnName}
                  {...provided.dragHandleProps}
                  onClick={() => {
                    setName(list.name);
                    startRename();
                  }}
                  onKeyDown={(event) => {
                    // Space is the keyboard drag of the library; Enter renames.
                    if (event.key === 'Enter') {
                      setName(list.name);
                      startRename();
                    }
                  }}
                >
                  {list.name}
                </Text>
                <Menu position="bottom-end" withinPortal>
                  <Menu.Target>
                    <ActionIcon variant="subtle" color="gray" size="sm" aria-label={t('nav.menu')}>
                      <IconDots size={16} />
                    </ActionIcon>
                  </Menu.Target>
                  <Menu.Dropdown>
                    <Menu.Item
                      leftSection={<IconPencil size={14} />}
                      onClick={() => {
                        setName(list.name);
                        startRename();
                      }}
                    >
                      {t('common.edit')}
                    </Menu.Item>
                    <Menu.Item color={danger} leftSection={<IconTrash size={14} />} onClick={openConfirm}>
                      {t('common.delete')}
                    </Menu.Item>
                  </Menu.Dropdown>
                </Menu>
              </>
            )}
          </div>

          <Droppable droppableId={`cards-${list.id}`} type="CARD">
            {(drop, snapshot) => (
              <div
                ref={drop.innerRef}
                {...drop.droppableProps}
                className={snapshot.isDraggingOver ? `${classes.cards} ${classes.cardsDropping}` : classes.cards}
              >
                {list.cards.map((card, cardIndex) => (
                  <CardItem key={card.id} card={card} index={cardIndex} />
                ))}
                {drop.placeholder}
              </div>
            )}
          </Droppable>
          <AddCard listId={list.id} />

          <Confirm
            opened={confirming}
            title={t('common.delete')}
            confirmLabel={t('common.delete')}
            danger
            pending={remove.isPending}
            onClose={closeConfirm}
            onConfirm={() =>
              remove
                .mutateAsync(list.id)
                .catch(reportError)
                .finally(closeConfirm)
            }
          >
            {t('board.confirmDeleteList', { name: list.name })}
          </Confirm>
        </div>
      )}
    </Draggable>
  );
}

/** A card of a column: what is on it, and a way to open it. */
function CardItem({ card, index }: { card: Card; index: number }) {
  const { openCard } = useBoardActions();

  return (
    <Draggable draggableId={`card-${card.id}`} index={index}>
      {(provided, snapshot) => (
        <div
          ref={provided.innerRef}
          {...provided.draggableProps}
          {...provided.dragHandleProps}
          className={classes.card}
          style={{
            ...provided.draggableProps.style,
            borderColor: snapshot.isDragging ? 'var(--mantine-color-blue-outline)' : undefined,
          }}
          onClick={() => openCard(card.id)}
          onKeyDown={(event) => {
            if (event.key === 'Enter') openCard(card.id);
          }}
        >
          {card.labels.length > 0 && (
            <Group gap={4} mb={6}>
              {card.labels.map((label) => (
                <span key={label.id} className={classes.label} style={{ background: label.color }} title={label.name} />
              ))}
            </Group>
          )}
          <Text size="sm" lh={1.35} style={{ overflowWrap: 'anywhere' }}>
            {card.title}
          </Text>
          {(card.due_date || card.recurrence || card.in_reminders || card.checklist_total > 0 || card.attachment_count > 0 || card.members.length > 0) && (
            <Group gap={6} mt={8} justify="space-between" wrap="nowrap">
              <Group gap={6} wrap="nowrap">
                {card.recurrence && <RepeatBadge rule={card.recurrence} />}
                {card.due_date && <DueBadge date={card.due_date} time={card.due_time || undefined} />}
                {card.in_reminders && <ReminderBadge />}
                {card.checklist_total > 0 && (
                  <Badge variant="light" color="gray" leftSection={<IconListCheck size={12} />} styles={{ root: { textTransform: 'none' } }}>
                    {card.checklist_done}/{card.checklist_total}
                  </Badge>
                )}
                {card.attachment_count > 0 && (
                  <Badge variant="light" color="gray" leftSection={<IconPaperclip size={12} />} styles={{ root: { textTransform: 'none' } }}>
                    {card.attachment_count}
                  </Badge>
                )}
              </Group>
              <MemberAvatars users={card.members} max={2} />
            </Group>
          )}
        </div>
      )}
    </Draggable>
  );
}

/** Adds a card to the end of a list. Enter adds one more right away. */
function AddCard({ listId }: { listId: number }) {
  const { boardId } = useBoardActions();
  const { t } = useTranslation();
  const create = useCreateCard(boardId);
  const [open, { open: show, close }] = useDisclosure(false);
  const [title, setTitle] = useState('');

  const add = async () => {
    const text = title.trim();
    if (!text) return;
    setTitle('');
    try {
      await create.mutateAsync({ listId, title: text });
    } catch (err) {
      reportError(err);
      setTitle(text);
    }
  };
  const closeAndForget = () => {
    setTitle('');
    close();
  };

  if (!open) {
    return (
      <Button
        variant="subtle"
        size="compact-sm"
        className={classes.addCard}
        fullWidth
        justify="flex-start"
        leftSection={<IconPlus size={16} />}
        onClick={show}
      >
        {t('board.addCard')}
      </Button>
    );
  }
  return (
    <Stack className={classes.addCard} gap={6}>
      <TextInput
        size="sm"
        autoFocus
        aria-label={t('board.cardTitle')}
        placeholder={t('board.cardTitle')}
        value={title}
        onChange={(event) => setTitle(event.currentTarget.value)}
        onKeyDown={(event) => {
          if (event.key === 'Enter') {
            event.preventDefault();
            void add();
          }
          if (event.key === 'Escape') closeAndForget();
        }}
      />
      <Group gap={6}>
        <Button size="compact-sm" disabled={!title.trim()} loading={create.isPending} onClick={() => void add()}>
          {t('common.add')}
        </Button>
        <ActionIcon variant="subtle" color="gray" size="sm" aria-label={t('common.close')} onClick={closeAndForget}>
          <IconX size={16} />
        </ActionIcon>
      </Group>
    </Stack>
  );
}
