import { DragDropContext, Draggable, Droppable, type DropResult } from '@hello-pangea/dnd';
import { ActionIcon, Badge, Button, Group, Menu, Paper, Stack, Text, Title, VisuallyHidden } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import { IconDots, IconGripVertical, IconInfoCircle, IconLock, IconPlus, IconTrash } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';

import { danger } from '@/app/theme';
import { useBoards, useDeleteBoard, useMoveBoard } from '@/shared/api/boardQueries';
import { errorKey } from '@/shared/api/errors';
import type { BoardListItem } from '@/shared/api/types';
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

/** How many lists a row names: three on a phone, and six where there is room. The rest is counted. */
const LISTS_SHOWN = 3;
const LISTS_SHOWN_WIDE = 6;

/**
 * One board in the list: a card that says what the board holds, its lists
 * with how many of their cards are open. What the card says opens the board
 * and drags it; the menu beside it changes and deletes it.
 */
function BoardRow({ board, index }: { board: BoardListItem; index: number }) {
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

  const shown = board.lists.slice(0, LISTS_SHOWN_WIDE);
  // What a phone leaves out from among them, and what every screen leaves out.
  const nearer = shown.length - LISTS_SHOWN;
  const farther = board.lists.length - LISTS_SHOWN_WIDE;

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
          {/* What the card says of the board is the handle that drags it; a click without a drag opens it. */}
          <Link to={`/boards/${board.id}`} className={classes.text} {...provided.dragHandleProps} role="link">
            <Group gap={8} wrap="nowrap">
              <Text fw={600} lineClamp={1} className={classes.name}>
                {board.name}
              </Text>
              {board.visibility === 'members' && (
                <>
                  <Badge variant="light" color="gray" leftSection={<IconLock size={12} />} visibleFrom="sm" style={{ textTransform: 'none' }}>
                    {t('boards.membersOnly')}
                  </Badge>
                  {/* On a phone the words would take the room of the name. */}
                  <Badge variant="light" color="gray" hiddenFrom="sm" aria-label={t('boards.membersOnly')}>
                    <IconLock size={12} />
                  </Badge>
                </>
              )}
            </Group>
            {board.description && (
              <Text size="sm" c="dimmed" lineClamp={1} mt={2}>
                {board.description}
              </Text>
            )}
            <div className={classes.foot}>
              {shown.length > 0 && (
                <div className={classes.lists}>
                  {shown.map((list, at) => (
                    <Text
                      key={list.id}
                      component="span"
                      size="sm"
                      className={classes.list}
                      data-empty={list.open_cards === 0 || undefined}
                      visibleFrom={at >= LISTS_SHOWN ? 'sm' : undefined}
                    >
                      <span className={classes.listName}>{list.name}</span>
                      {/* Whoever hears the row instead of reading it is told what the number counts. */}
                      <VisuallyHidden>
                        , {t('boards.openCards')}: {list.open_cards}
                      </VisuallyHidden>
                      <span className={classes.count} aria-hidden="true">
                        {list.open_cards}
                      </span>
                    </Text>
                  ))}
                  {nearer > 0 && (
                    <>
                      <Text component="span" size="sm" className={classes.list} aria-hidden="true" hiddenFrom="sm">
                        +{nearer}
                      </Text>
                      <VisuallyHidden hiddenFrom="sm">{t('boards.moreLists', { count: nearer })}</VisuallyHidden>
                    </>
                  )}
                  {farther > 0 && (
                    <>
                      <Text component="span" size="sm" className={classes.list} aria-hidden="true" visibleFrom="sm">
                        +{farther}
                      </Text>
                      <VisuallyHidden visibleFrom="sm">{t('boards.moreLists', { count: farther })}</VisuallyHidden>
                    </>
                  )}
                </div>
              )}
              <div className={classes.members}>
                <MemberAvatars users={board.members} max={3} />
              </div>
            </div>
          </Link>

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
