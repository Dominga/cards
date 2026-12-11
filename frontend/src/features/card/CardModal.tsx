import {
  ActionIcon,
  Alert,
  Box,
  Button,
  Grid,
  Group,
  Menu,
  SegmentedControl,
  Select,
  Stack,
  Switch,
  Text,
  Textarea,
  VisuallyHidden,
} from '@mantine/core';
import { useDisclosure, useMediaQuery } from '@mantine/hooks';
import { notifications } from '@mantine/notifications';
import { IconArrowBackUp, IconCheck, IconDots, IconTrash, IconX } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { danger } from '@/app/theme';
import { useCard, useDeleteCard, useMoveCardToList, useSetCardDone, useUpdateCard, type CardChange } from '@/shared/api/boardQueries';
import { errorKey } from '@/shared/api/errors';
import { useUsers, useZone } from '@/shared/api/queries';
import type { Board, BoardList, BoardDetail, Card, Label, Visibility } from '@/shared/api/types';
import { DateField, TimeField } from '@/shared/components/DateFields';
import { Confirm } from '@/shared/components/Confirm';
import { ErrorState } from '@/shared/components/ErrorState';
import { Block, FieldSkeleton, Loading } from '@/shared/components/Skeletons';
import { UserSelect } from '@/shared/components/UserSelect';
import { Window } from '@/shared/components/Window';
import { unionUsers } from '@/shared/lib/name';
import { reportError } from '@/shared/lib/report';
import { inZone } from '@/shared/lib/zone';
import { useDraft } from '@/shared/lib/useDraft';

import { Attachments } from './Attachments';
import { Checklist } from './Checklist';
import { LabelPicker } from './LabelPicker';
import { RepeatControl } from './RepeatControl';
import classes from './CardModal.module.css';

type Props = {
  cardId: number | null;
  /** The board of the card with its lists and labels. It can be absent while the board of a card opened from the calendar is still loading. */
  home: BoardDetail | null;
  /** Why there is nothing to show, when the card or its board could not be loaded. */
  problem?: string;
  onClose: () => void;
};

/** One card, opened over its board. On a phone the window takes the whole screen. */
export function CardModal({ cardId, home, problem, onClose }: Props) {
  const { t } = useTranslation();
  const narrow = useMediaQuery('(max-width: 48rem)');
  // While the window closes there is no card in the address any more; the last one is still shown.
  const [shownId, setShownId] = useState(cardId);
  if (cardId !== null && cardId !== shownId) setShownId(cardId);
  const card = useCard(cardId ?? shownId);
  // The same goes for the board of a card opened from the calendar. While a
  // window is open only the board of its card will do; another one is still loading.
  const [lastHome, setLastHome] = useState(home);
  if (home && home !== lastHome) setLastHome(home);
  const shown = cardId === null ? lastHome : home;
  const failure = problem ?? (card.isError ? t(errorKey(card.error)) : null);

  return (
    <Window
      opened={cardId !== null}
      onClose={onClose}
      size="xl"
      fullScreen={narrow ?? false}
      centered={!narrow}
      withCloseButton={false}
      /* The window is named after its card, and opens with the focus on that
         name: whoever hears the page learns which card opened, and the first
         control is not run into. The header holds the name alone and takes no room. */
      title={
        <VisuallyHidden tabIndex={-1} data-autofocus className={classes.name}>
          {card.data?.title ?? t('card.window')}
        </VisuallyHidden>
      }
      classNames={{ body: classes.body, header: classes.header }}
      styles={{
        content: { display: 'flex', flexDirection: 'column', overflow: 'hidden' },
        body: { overflowY: 'auto' },
      }}
    >
      {failure ? (
        // The body leaves its bottom edge to the bar of the action, which a message does not have.
        <Box mb="md">
          <ErrorState message={failure} />
        </Box>
      ) : card.data && shown ? (
        <CardDetails
          key={card.data.id}
          card={card.data}
          boardId={shown.board.id}
          board={shown.board}
          lists={shown.lists}
          labels={shown.labels}
          onClose={onClose}
        />
      ) : (
        <CardSkeleton />
      )}
    </Window>
  );
}

type DetailProps = {
  card: Card;
  boardId: number;
  board: Board;
  lists: BoardList[];
  labels: Label[];
  onClose: () => void;
};

/** A card with everything that can be changed on it. Every change is saved as it is made. */
function CardDetails({ card, boardId, board, lists, labels, onClose }: DetailProps) {
  const { t, i18n } = useTranslation();
  const zone = useZone();
  const update = useUpdateCard(boardId, card.id);
  const setDone = useSetCardDone(boardId, card.id);
  const remove = useDeleteCard(boardId, card.id);
  const moveToList = useMoveCardToList(boardId, card.id);
  const [confirming, { open: openConfirm, close: closeConfirm }] = useDisclosure(false);
  const title = useDraft(card.title);
  const description = useDraft(card.description);

  /** Sends a change, based on the version of the card this window shows. */
  const save = (change: CardChange) => update.mutate(change, { onError: reportError });

  const saveTitle = () => {
    title.onBlur();
    const next = title.draft.trim();
    // A card needs its title: an emptied one stays as it was.
    if (!next || next === card.title) title.setDraft(card.title);
    else save({ title: next });
  };
  const saveDescription = () => {
    description.onBlur();
    const next = description.draft.trim();
    if (next !== card.description) save({ description: next });
  };

  /** Saves a date; its time goes with it when the date is removed. */
  const saveDate = (field: 'start' | 'due', date: string) => {
    // The days of a repeating card count from a date: the repeat goes first.
    if (!date && card.recurrence) {
      notifications.show({ message: t('card.repeat.needsDate'), color: 'red' });
      return;
    }
    const other = field === 'start' ? card.due_date : card.start_date;
    if (date && other && (field === 'start' ? date > other : date < other)) {
      notifications.show({ message: t('card.errors.order'), color: 'red' });
      return;
    }
    save(field === 'start' ? { start_date: date, start_time: date ? card.start_time : '' } : { due_date: date, due_time: date ? card.due_time : '' });
  };

  const done = Boolean(card.done_at);
  const updated = t('card.updated', { when: inZone(card.updated_at, zone).locale(i18n.language).format('D MMM YYYY, HH:mm') });
  // On a private board only its members can be members of a card: the others could not see it.
  const known = useUsers();
  // Those already on the card come first, so that their names are known before the users are loaded.
  const onBoard = unionUsers(board.members, card.members);
  const candidates = board.visibility === 'members' ? onBoard : unionUsers(onBoard, known.data?.users ?? []);

  const onDelete = async () => {
    try {
      await remove.mutateAsync();
      onClose();
    } catch (err) {
      closeConfirm();
      reportError(err);
    }
  };

  return (
    <>
      <Stack gap="md">
        <Group justify="space-between" align="flex-start" gap="xs" wrap="nowrap">
          <div className={classes.top}>
            <LabelPicker card={card} labels={labels} boardId={boardId} save={save} />
            <Textarea
              variant="unstyled"
              autosize
              minRows={1}
              maxRows={6}
              size="xl"
              fw={700}
              aria-label={t('card.titlePlaceholder')}
              value={title.draft}
              onChange={(event) => title.setDraft(event.currentTarget.value)}
              onFocus={title.onFocus}
              onBlur={saveTitle}
              onKeyDown={(event) => {
                if (event.key === 'Enter') event.currentTarget.blur();
              }}
            />
          </div>
          <Group gap={0} wrap="nowrap">
            <Menu position="bottom-end" withinPortal>
              <Menu.Target>
                <ActionIcon variant="subtle" color="gray" size="lg" aria-label={t('nav.menu')}>
                  <IconDots size={20} />
                </ActionIcon>
              </Menu.Target>
              <Menu.Dropdown>
                <Menu.Item color={danger} leftSection={<IconTrash size={16} />} onClick={openConfirm}>
                  {t('common.delete')}
                </Menu.Item>
              </Menu.Dropdown>
            </Menu>
            <ActionIcon variant="subtle" color="gray" size="lg" aria-label={t('common.close')} onClick={onClose}>
              <IconX size={20} />
            </ActionIcon>
          </Group>
        </Group>

        {done && (
          <Alert color="green" icon={<IconCheck size={16} />}>
            <Group justify="space-between" gap="xs" wrap="nowrap">
              <Stack gap={0}>
                <Text size="sm">{t('card.doneOn', { date: inZone(card.done_at, zone).locale(i18n.language).format('D MMM') })}</Text>
                {/* The server made the card for the next time as the card was completed. */}
                {card.recurrence && (
                  <Text size="sm" c="dimmed">
                    {t('card.doneRepeat')}
                  </Text>
                )}
              </Stack>
              <Button
                size="compact-xs"
                variant="light"
                color="green"
                leftSection={<IconArrowBackUp size={14} />}
                loading={setDone.isPending}
                onClick={() => setDone.mutate(false, { onError: reportError })}
              >
                {t('card.reopen')}
              </Button>
            </Group>
          </Alert>
        )}

        {/* A tablet and a computer read two columns, the properties beside the rest. A phone reads one:
            what the card says first, the description, then its properties, its files and its checklist. */}
        <Grid columnGap="md" rowGap="lg">
          <Grid.Col span={{ base: 12, sm: 5 }}>
            <Stack gap="sm">
              <Select
                label={t('card.list')}
                aria-label={t('card.list')}
                allowDeselect={false}
                disabled={done || lists.length < 2}
                data={lists.map((list) => ({ value: String(list.id), label: list.name }))}
                value={String(card.list_id)}
                onChange={(value) => {
                  if (value) moveToList.mutate(Number(value), { onError: reportError });
                }}
              />
              <div>
                <Text size="sm" fw={500} mb={4}>
                  {t('card.who')}
                </Text>
                <SegmentedControl
                  size="sm"
                  fullWidth
                  aria-label={t('card.who')}
                  disabled={update.isPending}
                  value={card.visibility}
                  data={[
                    { value: 'all', label: t('boards.family') },
                    { value: 'members', label: t('boards.membersOnly') },
                  ]}
                  onChange={(value) => save({ visibility: value as Visibility })}
                />
              </div>
              <UserSelect
                label={t('card.members')}
                disabled={update.isPending}
                users={candidates}
                value={card.members.map((member) => String(member.id))}
                onChange={(ids) => {
                  // A private card keeps at least one member.
                  if (ids.length === 0 && card.visibility === 'members') {
                    notifications.show({ message: t('boards.errors.lastMember'), color: 'red' });
                    return;
                  }
                  save({ member_ids: ids.map(Number) });
                }}
              />
              <DateField label={t('card.start')} value={card.start_date} onChange={(date) => saveDate('start', date)} />
              {/* A time belongs to a day: the field comes with the date. */}
              {card.start_date && (
                <TimeField label={t('card.time')} value={card.start_time} onChange={(start_time) => save({ start_time })} />
              )}
              <DateField label={t('card.due')} value={card.due_date} onChange={(date) => saveDate('due', date)} />
              {card.due_date && (
                <TimeField label={t('card.time')} value={card.due_time} onChange={(due_time) => save({ due_time })} />
              )}
              {/* A card with a day is among the reminders by it already: the switch says why it is off. */}
              <Switch
                size="sm"
                label={t('card.reminders.label')}
                // The whole body of a switch is its label, the description inside it: the input is named by its label alone.
                aria-label={t('card.reminders.label')}
                description={card.in_reminders || !card.due_date ? t('card.reminders.hint') : t('card.reminders.byDate')}
                checked={card.in_reminders}
                disabled={done || update.isPending}
                onChange={(event) => save({ in_reminders: event.currentTarget.checked })}
              />
              <RepeatControl card={card} disabled={done || update.isPending} save={save} />
            </Stack>
          </Grid.Col>
          <Grid.Col span={{ base: 12, sm: 7 }} order={{ base: -1, sm: 0 }}>
            <Textarea
              label={t('common.description')}
              placeholder={t('card.description')}
              autosize
              minRows={4}
              value={description.draft}
              onChange={(event) => description.setDraft(event.currentTarget.value)}
              onFocus={description.onFocus}
              onBlur={saveDescription}
            />
          </Grid.Col>
          <Grid.Col span={{ base: 12, sm: 7 }} offset={{ base: 0, sm: 5 }}>
            <Attachments card={card} boardId={boardId} />
          </Grid.Col>
          <Grid.Col span={{ base: 12, sm: 7 }} offset={{ base: 0, sm: 5 }}>
            <Checklist card={card} boardId={boardId} />
          </Grid.Col>
        </Grid>
        {/* On a phone the action has the bar to itself; when the card was changed stands at the end of what it says. */}
        <Text hiddenFrom="sm" size="xs" c="dimmed" ta="right">
          {updated}
        </Text>
      </Stack>

      {/* The action stays in sight, whatever the window scrolls above it. */}
      <Group className={classes.action} justify="space-between" align="center" gap="xs" wrap="nowrap">
        {done ? (
          <Button
            className={classes.act}
            variant="light"
            color="green"
            leftSection={<IconArrowBackUp size={16} />}
            loading={setDone.isPending}
            onClick={() => setDone.mutate(false, { onError: reportError })}
          >
            {t('card.reopen')}
          </Button>
        ) : (
          <Button
            className={classes.act}
            color="green"
            leftSection={<IconCheck size={16} />}
            loading={setDone.isPending}
            onClick={() => setDone.mutate(true, { onError: reportError })}
          >
            {t('card.done')}
          </Button>
        )}
        <Text visibleFrom="sm" size="xs" c="dimmed">
          {updated}
        </Text>
      </Group>

      <ConfirmDelete
        opened={confirming}
        pending={remove.isPending}
        title={card.title}
        onClose={closeConfirm}
        onConfirm={() => void onDelete()}
      />
    </>
  );
}

type ConfirmProps = {
  opened: boolean;
  pending: boolean;
  title: string;
  onClose: () => void;
  onConfirm: () => void;
};

function ConfirmDelete({ opened, pending, title, onClose, onConfirm }: ConfirmProps) {
  const { t } = useTranslation();
  return (
    <Confirm
      opened={opened}
      title={t('common.delete')}
      confirmLabel={t('common.delete')}
      danger
      pending={pending}
      onClose={onClose}
      onConfirm={onConfirm}
    >
      {t('card.confirmDelete', { name: title })}
    </Confirm>
  );
}

/**
 * The window of a card while the card is on its way: the form as it will
 * stand, with its fields where a phone has them, under the description, and
 * the bar of its action already in its place.
 */
function CardSkeleton() {
  return (
    <Loading>
      <Stack gap="md">
        <Group justify="space-between" align="flex-start" gap="xs" wrap="nowrap">
          <div className={classes.top}>
            <Block h={14} w={60} mt="calc((var(--app-touch, 1.375rem) - 14px) / 2)" radius="sm" />
            <Block h={22} w="52%" my={19} />
          </div>
          <Group gap={0} wrap="nowrap">
            <Block w={20} h={20} m="calc((var(--app-touch, 2.125rem) - 20px) / 2)" radius="sm" />
            <Block w={20} h={20} m="calc((var(--app-touch, 2.125rem) - 20px) / 2)" radius="sm" />
          </Group>
        </Group>
        <Grid columnGap="md" rowGap="lg">
          <Grid.Col span={{ base: 12, sm: 5 }}>
            <Stack gap={15}>
              <FieldSkeleton />
              <FieldSkeleton />
              <FieldSkeleton name="28%" />
              <FieldSkeleton name="14%" />
              <FieldSkeleton name="14%" />
              <FieldSkeleton name="16%" />
              <div>
                {/* The switch of Reminders and the lines under it that tell what it does. */}
                <Block h={24} w={36} radius={16} />
                <Stack gap={2} mt={4} ml={46}>
                  <Block h={10} />
                  <Block h={10} w="92%" />
                  <Block h={10} w="58%" />
                </Stack>
              </div>
              <FieldSkeleton name="30%" />
            </Stack>
          </Grid.Col>
          <Grid.Col span={{ base: 12, sm: 7 }} order={{ base: -1, sm: 0 }}>
            <FieldSkeleton tall name="17%" />
          </Grid.Col>
        </Grid>
      </Stack>
      <Group className={classes.action} justify="space-between" align="center" gap="xs" wrap="nowrap">
        <Block className={classes.act} h="var(--app-touch, 2.25rem)" w={114} radius="md" />
        <Block h={12} w={170} visibleFrom="sm" />
      </Group>
    </Loading>
  );
}
