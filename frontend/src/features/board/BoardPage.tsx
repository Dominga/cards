import { DragDropContext, Droppable, type DropResult } from '@hello-pangea/dnd';
import { ActionIcon, Badge, Button, Center, Group, Loader, Menu, Modal, Stack, Text, TextInput, Title } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import { IconChecks, IconDots, IconInfoCircle, IconLock, IconPlus, IconTags, IconX } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams, useSearchParams } from 'react-router';

import { useBoard, useCreateList, useMoveCard, useMoveList } from '@/shared/api/boardQueries';
import { errorKey } from '@/shared/api/errors';
import type { Board, BoardList, Card, Label } from '@/shared/api/types';
import { ErrorState } from '@/shared/components/ErrorState';
import { MemberAvatars } from '@/shared/components/MemberAvatars';
import { BoardForm } from '@/features/boards/BoardForm';
import { CardModal } from '@/features/card/CardModal';
import { LabelsModal } from '@/features/labels/LabelsModal';
import { reportError } from '@/shared/lib/report';

import { DoneDrawer } from './DoneDrawer';
import { ListColumn } from './ListColumn';
import classes from './BoardPage.module.css';
import { BoardContext, useBoardActions } from './boardContext';

// What is dragged: a whole list, or a card.
const LIST = 'LIST';
const CARD = 'CARD';

/** One board: its lists side by side, each with its cards. */
export function BoardPage() {
  const { t } = useTranslation();
  const { id } = useParams();
  const boardId = Number(id);
  const board = useBoard(boardId);
  const moveCard = useMoveCard(boardId);
  const moveList = useMoveList(boardId);
  const [searchParams, setSearchParams] = useSearchParams();

  // The open card is part of the address, so the back button of a phone closes it.
  const openCard = (cardId: number) => setSearchParams({ card: String(cardId) });
  const closeCard = () => setSearchParams({}, { replace: true });
  const openCardId = Number(searchParams.get('card')) || null;

  if (board.isPending) {
    return (
      <Center h="60vh">
        <Loader />
      </Center>
    );
  }
  if (board.isError || !board.data) {
    return <ErrorState message={t(errorKey(board.error))} onRetry={() => void board.refetch()} />;
  }
  const { lists, labels, done } = board.data;

  const onDragEnd = (result: DropResult) => {
    if (result.reason !== 'DROP' || !result.destination) return;
    if (result.type === LIST) {
      if (result.destination.index !== result.source.index) {
        moveList.mutate(
          { listId: Number(result.draggableId.slice(LIST.length + 1)), index: result.destination.index },
          { onError: reportError },
        );
      }
      return;
    }
    moveCard.mutate(
      {
        cardId: Number(result.draggableId.slice(CARD.length + 1)),
        listId: Number(result.destination.droppableId.slice('cards-'.length)),
        index: result.destination.index,
      },
      { onError: reportError },
    );
  };

  return (
    <BoardContext.Provider value={{ boardId, openCard }}>
      <div className={classes.page}>
        <BoardHeader board={board.data.board} lists={lists} labels={labels} done={done} />
        <DragDropContext onDragEnd={onDragEnd} dragHandleUsageInstructions={t('board.dragHint')}>
          <Droppable droppableId="lists" direction="horizontal" type={LIST}>
            {(provided) => (
              <div ref={provided.innerRef} {...provided.droppableProps} className={classes.lists}>
                {lists.map((list, index) => (
                  <ListColumn key={list.id} list={list} index={index} />
                ))}
                {provided.placeholder}
                <AddList />
              </div>
            )}
          </Droppable>
        </DragDropContext>
      </div>

      <CardModal
        boardId={boardId}
        cardId={openCardId}
        board={board.data.board}
        lists={lists}
        labels={labels}
        onClose={closeCard}
      />
    </BoardContext.Provider>
  );
}

type HeaderProps = {
  board: Board;
  lists: BoardList[];
  labels: Label[];
  done: Card[];
};

/** The name of the board and its menu: about the board, labels, completed cards. */
function BoardHeader({ board, lists, labels, done }: HeaderProps) {
  const { t } = useTranslation();
  const [about, { open: openAbout, close: closeAbout }] = useDisclosure(false);
  const [labelsOpen, { open: openLabels, close: closeLabels }] = useDisclosure(false);
  const [doneOpen, { open: openDone, close: closeDone }] = useDisclosure(false);

  return (
    <>
      <Group justify="space-between" align="flex-start" gap="xs" wrap="nowrap" mb="sm">
        <div className={classes.headText}>
          <Group gap={8} wrap="nowrap">
            <Title order={2} lineClamp={2}>
              {board.name}
            </Title>
            {board.visibility === 'members' && (
              <>
                <Badge variant="light" color="gray" leftSection={<IconLock size={12} />} visibleFrom="sm" style={{ textTransform: 'none' }}>
                  {t('boards.membersOnly')}
                </Badge>
                {/* On a phone the words would leave no room for the name. */}
                <Badge variant="light" color="gray" hiddenFrom="sm" aria-label={t('boards.membersOnly')}>
                  <IconLock size={12} />
                </Badge>
              </>
            )}
          </Group>
          {board.description && (
            <Text size="sm" c="dimmed" lineClamp={1}>
              {board.description}
            </Text>
          )}
        </div>
        <Group gap={8} wrap="nowrap">
          {board.visibility === 'members' && <MemberAvatars users={board.members} max={4} />}
          <Menu position="bottom-end" withinPortal>
            <Menu.Target>
              <ActionIcon variant="subtle" color="gray" size="lg" aria-label={t('nav.menu')}>
                <IconDots size={20} />
              </ActionIcon>
            </Menu.Target>
            <Menu.Dropdown>
              <Menu.Item leftSection={<IconInfoCircle size={16} />} onClick={openAbout}>
                {t('board.about')}
              </Menu.Item>
              <Menu.Item leftSection={<IconTags size={16} />} onClick={openLabels}>
                {t('board.labels')}
              </Menu.Item>
              <Menu.Item leftSection={<IconChecks size={16} />} onClick={openDone}>
                {t('board.showDone')}
              </Menu.Item>
            </Menu.Dropdown>
          </Menu>
        </Group>
      </Group>

      <Modal opened={about} onClose={closeAbout} title={t('board.about')} centered size="sm" closeButtonProps={{ 'aria-label': t('common.close') }}>
        <BoardForm board={board} onSaved={closeAbout} onCancel={closeAbout} />
      </Modal>
      <LabelsModal opened={labelsOpen} onClose={closeLabels} labels={labels} />
      <DoneDrawer opened={doneOpen} onClose={closeDone} done={done} lists={lists} />
    </>
  );
}

/** Adds a list at the end of the board. Enter adds one more right away. */
function AddList() {
  const { boardId } = useBoardActions();
  const { t } = useTranslation();
  const create = useCreateList(boardId);
  const [open, { open: show, close }] = useDisclosure(false);
  const [name, setName] = useState('');

  const add = async () => {
    const text = name.trim();
    if (!text) return;
    setName('');
    try {
      await create.mutateAsync(text);
    } catch (err) {
      reportError(err);
      setName(text);
    }
  };
  const closeAndForget = () => {
    setName('');
    close();
  };

  if (!open) {
    return (
      <Button
        className={classes.addList}
        variant="subtle"
        size="compact-sm"
        fullWidth
        justify="flex-start"
        leftSection={<IconPlus size={16} />}
        onClick={show}
      >
        {t('board.addList')}
      </Button>
    );
  }
  return (
    <Stack className={classes.addList} gap={6} p={4}>
      <TextInput
        size="sm"
        autoFocus
        maxLength={100}
        aria-label={t('board.listName')}
        placeholder={t('board.listName')}
        value={name}
        onChange={(event) => setName(event.currentTarget.value)}
        onKeyDown={(event) => {
          if (event.key === 'Enter') {
            event.preventDefault();
            void add();
          }
          if (event.key === 'Escape') closeAndForget();
        }}
      />
      <Group gap={6}>
        <Button size="compact-sm" disabled={!name.trim()} loading={create.isPending} onClick={() => void add()}>
          {t('common.add')}
        </Button>
        <ActionIcon variant="subtle" color="gray" size="sm" aria-label={t('common.close')} onClick={closeAndForget}>
          <IconX size={16} />
        </ActionIcon>
      </Group>
    </Stack>
  );
}
