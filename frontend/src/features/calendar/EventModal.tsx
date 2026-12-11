import { Button, ColorSwatch, Grid, Group, SegmentedControl, Select, Stack, Switch, Text, TextInput, Textarea, UnstyledButton } from '@mantine/core';
import { TimeInput } from '@mantine/dates';
import { useForm } from '@mantine/form';
import { useDisclosure, useMediaQuery } from '@mantine/hooks';
import { notifications } from '@mantine/notifications';
import { IconTrash } from '@tabler/icons-react';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { ApiError } from '@/shared/api/client';
import { errorKey } from '@/shared/api/errors';
import { useCreateEvent, useDeleteEvent, useEvent, useUpdateEvent } from '@/shared/api/eventQueries';
import { useSession, useUsers, useZone } from '@/shared/api/queries';
import type { Event, Visibility } from '@/shared/api/types';
import { Confirm } from '@/shared/components/Confirm';
import { DateField } from '@/shared/components/DateFields';
import { ErrorState } from '@/shared/components/ErrorState';
import { Block, FieldSkeleton, Loading } from '@/shared/components/Skeletons';
import { UserSelect } from '@/shared/components/UserSelect';
import { Window } from '@/shared/components/Window';
import { colorNameKeys, labelSwatches } from '@/shared/lib/color';
import { unionUsers } from '@/shared/lib/name';
import { reportError } from '@/shared/lib/report';
import { inZone } from '@/shared/lib/zone';

import { endsTooEarly, eventChanges, eventValues, newEventValues, reminderChoices, type EventFormValues } from './eventForm';
import classes from './EventModal.module.css';

/** What the window shows: an event that exists, or a new one on a day (at a time). */
export type EventTarget = { kind: 'event'; id: number } | { kind: 'new'; date: string; time?: string };

const keyOf = (target: EventTarget) =>
  target.kind === 'event' ? `event-${target.id}` : `new-${target.date} ${target.time ?? ''}`;

type Props = {
  /** What to show; null closes the window. */
  target: EventTarget | null;
  onClose: () => void;
};

/** An event in a window: when and where, a note, and who sees it. Saved as a whole. */
export function EventModal({ target, onClose }: Props) {
  const { t } = useTranslation();
  const narrow = useMediaQuery('(max-width: 48rem)');
  // While the window closes there is no event in the address any more; the last one is still shown.
  const [held, setHeld] = useState(target);
  if (target && keyOf(target) !== (held ? keyOf(held) : null)) setHeld(target);
  const shown = target ?? held;
  if (!shown) return null;

  return (
    <Window
      opened={target !== null}
      onClose={onClose}
      title={shown.kind === 'event' ? t('event.title') : t('event.new')}
      size="md"
      fullScreen={narrow ?? false}
      centered={!narrow}
      closeButtonProps={{ 'aria-label': t('common.close') }}
    >
      <EventForm key={keyOf(shown)} target={shown} onClose={onClose} />
    </Window>
  );
}

function EventForm({ target, onClose }: { target: EventTarget; onClose: () => void }) {
  const { t } = useTranslation();
  const event = useEvent(target.kind === 'event' ? target.id : null);

  if (target.kind === 'new') {
    return <EventFields key="new" event={null} draft={target} onClose={onClose} />;
  }
  if (!event.data) {
    return event.isPending ? <EventSkeleton /> : <ErrorState message={t(errorKey(event.error))} />;
  }
  return <EventFields key={event.data.id} event={event.data} onClose={onClose} />;
}

/** The window of an event while the event is on its way: a form where its fields will be, and the bar of its buttons. */
function EventSkeleton() {
  return (
    <Loading>
      <Stack gap="sm">
        <FieldSkeleton name="16%" />
        <Group gap={10}>
          <Block h={24} w={36} radius={16} />
          <Block h={12} w={72} />
        </Group>
        <div>
          <Block h={12} w="14%" mb={8} />
          <Group gap={4}>
            {SWATCHES.map((at) => (
              <Block key={at} circle w={26} h={26} />
            ))}
          </Group>
        </div>
        <Grid gap="md">
          <Grid.Col span={{ base: 12, xs: 6 }}>
            <Stack gap={4}>
              <FieldSkeleton name="20%" />
              <FieldSkeleton name="18%" />
            </Stack>
          </Grid.Col>
          <Grid.Col span={{ base: 12, xs: 6 }}>
            <Stack gap={4}>
              <FieldSkeleton name="22%" />
              <FieldSkeleton name="18%" />
            </Stack>
          </Grid.Col>
        </Grid>
        <FieldSkeleton name="12%" />
        <FieldSkeleton tall name="18%" />
        <FieldSkeleton name="30%" />
        <FieldSkeleton name="26%" />
      </Stack>
      <Group className={classes.actions} justify="space-between">
        {/* On a phone the word of the delete button does not fit: its sign stays. */}
        <Block h={18} w={18} radius="sm" hiddenFrom="sm" />
        <Block h="var(--app-touch, 2.25rem)" w={96} radius="sm" visibleFrom="sm" />
        <Group gap="xs">
          <Block h="var(--app-touch, 2.25rem)" w={90} radius="md" />
          <Block h="var(--app-touch, 2.25rem)" w={113} radius="md" />
        </Group>
      </Group>
    </Loading>
  );
}

/** As many swatches as the form of an event has: its color by default, and one for each color of the palette. */
const SWATCHES = Array.from({ length: 1 + labelSwatches.length }, (_, at) => at);

const reminderKeys = {
  10: 'event.reminderOptions.10',
  30: 'event.reminderOptions.30',
  60: 'event.reminderOptions.60',
  120: 'event.reminderOptions.120',
  1440: 'event.reminderOptions.1440',
  2880: 'event.reminderOptions.2880',
  10080: 'event.reminderOptions.10080',
} as const;

type FieldProps = {
  /** null for a new event. */
  event: Event | null;
  /** The day (and the time) a new event starts on. */
  draft?: { date: string; time?: string };
  onClose: () => void;
};

/** The fields of one event. A new one starts from its day; an existing one keeps what was typed, whatever the server does meanwhile. */
function EventFields({ event, draft, onClose }: FieldProps) {
  const { t, i18n } = useTranslation();
  const { user: me } = useSession();
  const zone = useZone();
  const known = useUsers();
  const queryClient = useQueryClient();
  const create = useCreateEvent();
  // The hook needs an id even for a new event; one is never used then.
  const update = useUpdateEvent(event?.id ?? 0);
  const remove = useDeleteEvent(event?.id ?? 0);
  const [confirming, { open: openConfirm, close: closeConfirm }] = useDisclosure(false);

  const form = useForm<EventFormValues>({
    initialValues: event ? eventValues(event, zone) : newEventValues(draft?.date ?? '', draft?.time),
    validate: {
      title: (value) => (value.trim() ? null : t('event.errors.title')),
      startDate: (value) => (value ? null : t('common.required')),
      endDate: (value, values) => (!value ? t('common.required') : endsTooEarly(values) ? t('event.errors.order') : null),
      members: (value, values) => (values.visibility === 'members' && value.length === 0 ? t('boards.errors.lastMember') : null),
    },
  });
  const isPrivate = form.values.visibility === 'members';

  const onSubmit = form.onSubmit(async (values) => {
    try {
      await (event ? update.mutateAsync(eventChanges(values, zone)) : create.mutateAsync(eventChanges(values, zone)));
      onClose();
    } catch (err) {
      if (err instanceof ApiError && err.code === 'stale' && event) {
        // The event was changed by somebody else meanwhile. The next save is based on their version; what was typed stays.
        queryClient.invalidateQueries({ queryKey: ['event', event.id] });
        notifications.show({ message: t('event.errors.stale'), color: 'red' });
        return;
      }
      reportError(err);
    }
  });

  const onDelete = async () => {
    try {
      await remove.mutateAsync();
      onClose();
    } catch (err) {
      closeConfirm();
      reportError(err);
    }
  };

  /** Choosing a day moves the end along when the start would pass it. */
  const setStart = (date: string) => {
    form.setFieldValue('startDate', date);
    if (date && form.values.endDate && date > form.values.endDate) form.setFieldValue('endDate', date);
  };

  const setVisibility = (value: Visibility) => {
    form.setFieldValue('visibility', value);
    // Whoever makes an event private is on it first, as with a board or a card.
    if (value === 'members' && form.values.members.length === 0 && me) {
      form.setFieldValue('members', [String(me.id)]);
    }
  };

  // Those already on the event come first, so that their names are known before the users are loaded.
  const candidates = unionUsers(event?.members ?? [], known.data?.users ?? []);
  // A reminder set to a number the list does not offer is still shown.
  const offered = reminderChoices.some((minutes) => String(minutes) === form.values.reminder);
  const reminders = [
    { value: '', label: t('event.noReminder') },
    ...reminderChoices.map((minutes) => ({ value: String(minutes), label: t(reminderKeys[minutes]) })),
    ...(form.values.reminder && !offered ? [{ value: form.values.reminder, label: t('event.reminderIn', { minutes: form.values.reminder }) }] : []),
  ];

  return (
    <>
      <form onSubmit={onSubmit}>
        <Stack gap="sm">
          <TextInput
            label={t('event.name')}
            aria-label={t('event.name')}
            placeholder={t('event.namePlaceholder')}
            withAsterisk
            // A new event is typed into right away; an existing one opens where it was.
            autoFocus={!event}
            maxLength={200}
            {...form.getInputProps('title')}
          />
          <Switch label={t('event.allDay')} size="sm" {...form.getInputProps('allDay', { type: 'checkbox' })} />
          <div>
            <Text size="sm" fw={500} mb={4}>
              {t('event.color')}
            </Text>
            <ColorSwatches value={form.values.color} onChange={(color) => form.setFieldValue('color', color)} />
          </div>
          <Grid gap="md">
            <Grid.Col span={{ base: 12, xs: 6 }}>
              <Stack gap={4}>
                <DateField
                  label={t('event.start')}
                  value={form.values.startDate}
                  onChange={setStart}
                  error={form.errors.startDate}
                  clearable={false}
                />
                {!form.values.allDay && (
                  <TimeInput label={t('event.time')} aria-label={`${t('event.start')}: ${t('event.time')}`} {...form.getInputProps('startTime')} />
                )}
              </Stack>
            </Grid.Col>
            <Grid.Col span={{ base: 12, xs: 6 }}>
              <Stack gap={4}>
                <DateField
                  label={t('event.end')}
                  value={form.values.endDate}
                  onChange={(date) => form.setFieldValue('endDate', date)}
                  // The end is where an event that ends too early is wrong.
                  error={form.errors.endDate}
                  clearable={false}
                />
                {!form.values.allDay && (
                  <TimeInput label={t('event.time')} aria-label={`${t('event.end')}: ${t('event.time')}`} {...form.getInputProps('endTime')} />
                )}
              </Stack>
            </Grid.Col>
          </Grid>
          <TextInput label={t('event.location')} aria-label={t('event.location')} maxLength={200} {...form.getInputProps('location')} />
          <Textarea
            label={t('event.notes')}
            aria-label={t('event.notes')}
            autosize
            minRows={2}
            maxRows={8}
            maxLength={5000}
            {...form.getInputProps('notes')}
          />
          <div>
            <Select
              label={t('event.reminder')}
              allowDeselect={false}
              data={reminders}
              {...form.getInputProps('reminder')}
            />
            <Text size="xs" c="dimmed" mt={4}>
              {t('event.reminderHint')}
            </Text>
          </div>
          <div>
            <SegmentedControl
              aria-label={t('event.who')}
              fullWidth
              value={form.values.visibility}
              data={[
                { value: 'all', label: t('boards.family') },
                { value: 'members', label: t('boards.membersOnly') },
              ]}
              onChange={(value) => setVisibility(value as Visibility)}
            />
            {isPrivate && (
              <UserSelect users={candidates} label={t('boards.members')} mt="xs" {...form.getInputProps('members')} />
            )}
          </div>
          {event && (
            <Text size="xs" c="dimmed">
              {t('event.updated', { when: inZone(event.updated_at, zone).locale(i18n.language).format('D MMM YYYY, HH:mm') })}
            </Text>
          )}
        </Stack>
        {/* The buttons stay in sight, whatever the window scrolls above them. */}
        <Group className={classes.actions} justify={event ? 'space-between' : 'flex-end'}>
          {/* On a phone the three buttons share one row: the word of this one does not fit, the name is still told. */}
          {event && (
            <Button variant="subtle" color="red" aria-label={t('common.delete')} leftSection={<IconTrash size={16} />} onClick={openConfirm}>
              <span className={classes.deleteWord}>{t('common.delete')}</span>
            </Button>
          )}
          <Group gap="xs">
            <Button variant="default" onClick={onClose}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" loading={create.isPending || update.isPending}>
              {event ? t('common.save') : t('common.add')}
            </Button>
          </Group>
        </Group>
      </form>

      <Confirm
        opened={confirming}
        title={t('common.delete')}
        confirmLabel={t('common.delete')}
        danger
        pending={remove.isPending}
        onClose={closeConfirm}
        onConfirm={() => void onDelete()}
      >
        {t('event.confirmDelete', { name: event?.title ?? '' })}
      </Confirm>
    </>
  );
}

/** The colors an event can take, as buttons that show which one is chosen. */
function ColorSwatches({ value, onChange }: { value: string; onChange: (color: string) => void }) {
  const { t } = useTranslation();
  return (
    <Group gap={6}>
      {/* An event without a color of its own is blue on the calendar. */}
      <UnstyledButton className={classes.swatch} aria-pressed={value === ''} aria-label={t('event.colorDefault')} onClick={() => onChange('')}>
        <ColorSwatch color="#228be6" />
      </UnstyledButton>
      {labelSwatches.map((color) => (
        <UnstyledButton
          key={color}
          className={classes.swatch}
          aria-pressed={value === color}
          aria-label={t(colorNameKeys[color])}
          onClick={() => onChange(color)}
        >
          <ColorSwatch color={color} />
        </UnstyledButton>
      ))}
    </Group>
  );
}
