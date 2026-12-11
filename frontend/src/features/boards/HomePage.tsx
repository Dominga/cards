import { DragDropContext, Draggable, Droppable, type DropResult } from '@hello-pangea/dnd';
import { ActionIcon, Badge, Button, Group, Menu, Paper, Stack, Text, Title } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import { IconDots, IconGripVertical, IconInfoCircle, IconLock, IconPlus, IconTrash } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';

import { danger } from '@/app/theme';
import { useBoards, useDeleteBoard, useMoveBoard } from '@/shared/api/boardQueries';
import { errorKey } from '@/shared/api/errors';
import type { Board } from '@/shared/api/types';
import { Confirm } from '@/shared/components/Confirm';
import { ErrorState } from '@/shared/components/ErrorState';
import { MemberAvatars } from '@/shared/components/MemberAvatars';
import { Window } from '@/shared/components/Window';
import { reportError } from '@/shared/lib/report';

import { BoardForm } from './BoardForm';
import { HomeSkeleton } from './HomeSkeleton';
import classes from './HomePage.module.css';

/** The start page: the boards, in their order. */
export function HomePage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const boards = useBoards();
  const move = useMoveBoard();
  const [creating, { open: openCreate, close: closeCreate }] = useDisclosure(false);

  const onDragEnd = (result: DropResult) => {
    if (result.reason !== 'DROP' || !result.destination || result.destination.index === result.source.index) return;
    move.mutate({ boardId: Number(result.draggableId.slice('board-'.length)), index: result.destination.index }, { onError: reportError });
  };

  return (
    <Stack gap="md" maw={960}>
      <Group justify="space-between" align="flex-start">
        <div>
          <Title order={2}>{t('boards.title')}</Title>
          <Text size="sm" c="dimmed" mt={4}>
            {t('app.tagline')}
          </Text>
        </div>
        <Button leftSection={<IconPlus stroke={1.8} size={18} />} onClick={openCreate}>
          {t('boards.add')}
        </Button>
      </Group>

      {boards.isPending && <HomeSkeleton />}
      {boards.isError && <ErrorState message={t(errorKey(boards.error))} onRetry={() => void boards.refetch()} />}

      {boards.data?.boards.length === 0 && (
        <Paper withBorder p="xl" ta="center">
          <Text c="dimmed" maw={460} mx="auto">
            {t('boards.empty')}
          </Text>
        </Paper>
      )}

      {boards.data && boards.data.boards.length > 0 && (
        <DragDropContext onDragEnd={onDragEnd} dragHandleUsageInstructions={t('board.dragHint')}>
          <Droppable droppableId="boards" type="BOARD">
            {(provided) => (
              <Stack ref={provided.innerRef} {...provided.droppableProps} gap="xs">
                {boards.data.boards.map((board, index) => (
                  <BoardRow key={board.id} board={board} index={index} />
                ))}
                {provided.placeholder}
              </Stack>
            )}
          </Droppable>
        </DragDropContext>
      )}

      <Window opened={creating} onClose={closeCreate} title={t('boards.add')} centered size="sm" closeButtonProps={{ 'aria-label': t('common.close') }}>
        <BoardForm
          board={null}
          onSaved={(board) => {
            closeCreate();
            navigate(`/boards/${board.id}`);
          }}
          onCancel={closeCreate}
        />
      </Window>
    </Stack>
  );
}

/** One board in the list: open it, or change and delete it from its menu. */
function BoardRow({ board, index }: { board: Board; index: number }) {
  const { t } = useTranslation();
  const remove = useDeleteBoard();
  const [editing, { open: openEdit, close: closeEdit }] = useDisclosure(false);
  const [confirming, { open: openConfirm, close: closeConfirm }] = useDisclosure(false);

  const onDelete = async () => {
    try {
      await remove.mutateAsync(board.id);
      closeConfirm();
    } catch (err) {
      reportError(err);
    }
  };

  return (
    <Draggable draggableId={`board-${board.id}`} index={index}>
      {(provided, snapshot) => (
        <div
          ref={provided.innerRef}
          {...provided.draggableProps}
          className={classes.row}
          style={{
            ...provided.draggableProps.style,
            background: snapshot.isDragging ? 'var(--mantine-color-blue-light)' : undefined,
          }}
        >
          <IconGripVertical stroke={1.6} className={classes.grip} />
          {/* The name is the handle that drags the board; a click without a drag opens it. */}
          <Link to={`/boards/${board.id}`} className={classes.text} {...provided.dragHandleProps} role="link">
            <Text fw={600} lineClamp={1}>
              {board.name}
            </Text>
            {board.description && (
              <Text size="sm" c="dimmed" lineClamp={1}>
                {board.description}
              </Text>
            )}
          </Link>
          {board.visibility === 'members' && (
            <Badge variant="light" color="gray" leftSection={<IconLock size={12} />} visibleFrom="sm">
              {t('boards.membersOnly')}
            </Badge>
          )}
          <MemberAvatars users={board.members} max={3} />
          <Menu position="bottom-end" withinPortal>
            <Menu.Target>
              <ActionIcon variant="subtle" color="gray" aria-label={t('nav.menu')}>
                <IconDots size={18} />
              </ActionIcon>
            </Menu.Target>
            <Menu.Dropdown>
              <Menu.Item leftSection={<IconInfoCircle size={16} />} onClick={openEdit}>
                {t('board.about')}
              </Menu.Item>
              <Menu.Item color={danger} leftSection={<IconTrash size={16} />} onClick={openConfirm}>
                {t('common.delete')}
              </Menu.Item>
            </Menu.Dropdown>
          </Menu>

          <Window opened={editing} onClose={closeEdit} title={t('board.about')} centered size="sm" closeButtonProps={{ 'aria-label': t('common.close') }}>
            <BoardForm board={board} onSaved={closeEdit} onCancel={closeEdit} />
          </Window>
          <Confirm
            opened={confirming}
            title={t('common.delete')}
            confirmLabel={t('common.delete')}
            danger
            pending={remove.isPending}
            onConfirm={() => void onDelete()}
            onClose={closeConfirm}
          >
            {t('boards.confirmDelete', { name: board.name })}
          </Confirm>
        </div>
      )}
    </Draggable>
  );
}
