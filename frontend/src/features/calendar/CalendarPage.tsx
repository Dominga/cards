import { ActionIcon, Box, Button, Group, Stack, Text, Title, UnstyledButton } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import {
  Schedule,
  type MobileMonthViewRenderHeaderInput,
  type ScheduleEventData,
  type ScheduleLabelsOverride,
  type ScheduleViewLevel,
} from '@mantine/schedule';
import { IconCalendarEvent, IconChevronLeft, IconChevronRight, IconPlus } from '@tabler/icons-react';
import dayjs from 'dayjs';
import { useMemo, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'react-router';

import { useBoard, useCard } from '@/shared/api/boardQueries';
import { errorKey } from '@/shared/api/errors';
import { useCalendar } from '@/shared/api/eventQueries';
import { useZone } from '@/shared/api/queries';
import { CardModal } from '@/features/card/CardModal';
import { ErrorState } from '@/shared/components/ErrorState';
import { CLOCK, calendarEntries, calendarRange, cardOf, eventOf, isAllDay, type CalendarLayers, type CalendarView } from '@/shared/lib/calendar';
import { inZone, todayIn } from '@/shared/lib/zone';
import { readStoredLayers, storeLayers } from '@/shared/lib/storage';

import { EventModal, type EventTarget } from './EventModal';
import classes from './CalendarPage.module.css';

const VIEWS: CalendarView[] = ['month', 'week', 'day'];

/**
 * A day as the calendar names it. It says "YYYY-MM-DD 00:00:00" where one
 * would expect a date; the clock is not part of a day.
 */
function justDay(day: string): string {
  return day.slice(0, 10);
}

/** A day of the address (YYYY-MM-DD), or today on the clock of the zone. */
function dayParam(value: string | null, zone: string): string {
  return value && /^\d{4}-\d{2}-\d{2}$/.test(value) && dayjs(value).isValid() ? value : todayIn(zone);
}

function viewParam(value: string | null): CalendarView {
  return (VIEWS as string[]).includes(value ?? '') ? (value as CalendarView) : 'month';
}

/** Where the week and the day open: around now when today is in sight, and in the morning otherwise. Now is on the clock of the zone. */
function startScroll(date: string, view: CalendarView, zone: string): string {
  const now = inZone(dayjs(), zone);
  const inSight = view === 'day' ? now.isSame(date, 'day') : Math.abs(now.diff(date, 'day')) < 7;
  const hour = Math.max(8, inSight ? now.subtract(3, 'hour').hour() : 8);
  return `${String(hour).padStart(2, '0')}:00:00`;
}

/** The week and the day scroll inside themselves; this keeps them on the screen, under the toolbar. */
const GRID_HEIGHT = 'calc(100dvh - 17rem)';

/** The same for the month: its rows are as high as the library makes them, and a month of six weeks scrolls inside. */
const MONTH_HEIGHT = 'calc(100dvh - 12rem)';

/** The calendar offers a year as well; the address only knows the three views of the app. */
function toView(level: ScheduleViewLevel): CalendarView {
  return level === 'day' || level === 'week' ? level : 'month';
}

/** The address of the calendar with some of its parts replaced; null takes a part away. */
function withValues(current: URLSearchParams, values: Record<string, string | null>): URLSearchParams {
  const next = new URLSearchParams(current);
  for (const [key, value] of Object.entries(values)) {
    if (value === null) next.delete(key);
    else next.set(key, value);
  }
  return next;
}

/** The view and the day it shows are in the address; a window opened from it is a step in the history, so the back button of a phone closes it. */
export function CalendarPage() {
  const { t, i18n } = useTranslation();
  const [searchParams, setSearchParams] = useSearchParams();
  // Days and times are on the clock of the account, whatever the clock of the browser is.
  const zone = useZone();

  const today = todayIn(zone);
  const date = dayParam(searchParams.get('date'), zone);
  const view = viewParam(searchParams.get('view'));
  const [layers, setLayers] = useState<CalendarLayers>(readStoredLayers);
  const range = useMemo(() => calendarRange(view, date, zone), [view, date, zone]);
  // Chosen once for the days shown, so that the grid does not jump while it is looked at.
  const scrollTo = useMemo(() => startScroll(date, view, zone), [view, date, zone]);
  const calendar = useCalendar(range);
  const entries = useMemo(() => calendarEntries(calendar.data, layers, zone), [calendar.data, layers, zone]);
  // The library draws the line of the current time itself: it is told what the clock of the zone shows.
  const getCurrentTime = () => inZone(dayjs(), zone).format(CLOCK);
  // The day chosen on the calendar of a phone: the list under the month shows it, and a new event starts on it.
  const [chosen, setChosen] = useState(today);

  /** Shows another month, week or day without adding a step to the history. */
  const show = (next: { date?: string; view?: CalendarView }) => {
    const day = next.date ? dayParam(justDay(next.date), zone) : date;
    // In the current month the list of a phone starts at today; in another one at its first day.
    setChosen(day.slice(0, 7) === today.slice(0, 7) ? today : day);
    setSearchParams((current) => withValues(current, { date: day, view: next.view ?? view }), { replace: true });
  };

  const open = (values: Record<string, string | null>) => setSearchParams((current) => withValues(current, values));
  const closeWindows = () => setSearchParams((current) => withValues(current, { event: null, new: null, time: null, card: null }), { replace: true });

  const eventId = Number(searchParams.get('event')) || null;
  const cardId = Number(searchParams.get('card')) || null;
  const newDay = searchParams.get('new');
  const eventTarget: EventTarget | null = eventId
    ? { kind: 'event', id: eventId }
    : newDay && dayjs(newDay).isValid()
      ? { kind: 'new', date: newDay, time: searchParams.get('time') ?? undefined }
      : null;

  const openEntry = (entry: ScheduleEventData) => {
    const event = eventOf(entry);
    const card = cardOf(entry);
    if (event) open({ new: null, time: null, card: null, event: String(event.id) });
    else if (card) open({ event: null, new: null, time: null, card: String(card.id) });
  };

  /** Opens the window of a new event: whole day, or an hour from the time given. */
  const startEvent = (values: { date: string; time?: string }) =>
    open({ event: null, card: null, new: values.date, time: values.time ?? null });

  // From a phone the calendar always shows a month; otherwise the week and the day have times to start from.
  const narrow = useMediaQuery('(max-width: 48rem)');
  // Three letters of a weekday ("Пнд") read badly in Russian: a phone and a
  // tablet name a day with two letters ("Пн"), a computer with the whole word.
  const desktop = useMediaQuery('(min-width: 75em)', false, { getInitialValueInEffect: false });
  const weekdayFormat = desktop ? 'dddd' : 'dd';
  // The rows of the month are as high as the library makes them for three
  // events. Where six such rows would not stand on the screen, they show two
  // events and count the rest.
  const short = useMediaQuery('(max-height: 63em)');
  const addEvent = () => {
    if (view === 'month' || narrow) {
      startEvent({ date: chosen });
      return;
    }
    // Today it starts at the next full hour, another day in the morning.
    const start = date === today ? inZone(dayjs(), zone).add(1, 'hour').startOf('hour') : dayjs(`${date} 09:00`);
    startEvent({ date: start.format('YYYY-MM-DD'), time: start.format('HH:mm') });
  };

  const setLayer = (layer: keyof CalendarLayers, on: boolean) => {
    const next = { ...layers, [layer]: on };
    setLayers(next);
    storeLayers(next);
  };

  const labels = useMemo<ScheduleLabelsOverride>(
    () => ({
      day: t('calendar.views.day'),
      week: t('calendar.views.week'),
      month: t('calendar.views.month'),
      year: t('calendar.views.year'),
      switchToDayView: t('calendar.switchView.day'),
      switchToWeekView: t('calendar.switchView.week'),
      switchToMonthView: t('calendar.switchView.month'),
      switchToYearView: t('calendar.switchView.year'),
      allDay: t('calendar.allDay'),
      today: t('calendar.today'),
      previous: t('calendar.previous'),
      next: t('calendar.next'),
      selectMonth: t('calendar.selectMonth'),
      selectYear: t('calendar.selectYear'),
      viewSelectLabel: t('calendar.viewSelect'),
      noEvents: t('calendar.noEvents'),
      moreLabel: (count) => t('calendar.more', { count }),
      agenda: t('calendar.agenda'),
      timeSlot: t('calendar.timeSlot'),
    }),
    [t],
  );

  // On the grid an event with a time is named with the time first; the lists add it themselves.
  const renderEventBody = (entry: ScheduleEventData) =>
    isAllDay(entry) ? entry.title : `${dayjs(entry.start).format('HH:mm')} ${entry.title}`;

  // The calendar of a phone has no way from one month to the next of its own.
  const renderMobileHeader = ({ date: shown }: MobileMonthViewRenderHeaderInput) => (
    <Group className={classes.month} justify="center" gap="xs">
      <ActionIcon
        variant="subtle"
        size="lg"
        aria-label={t('calendar.prevMonth')}
        onClick={() => show({ date: dayjs(shown).subtract(1, 'month').format('YYYY-MM-DD') })}
      >
        <IconChevronLeft />
      </ActionIcon>
      <Text fw={600}>{dayjs(shown).locale(i18n.language).format('MMMM YYYY')}</Text>
      <ActionIcon
        variant="subtle"
        size="lg"
        aria-label={t('calendar.nextMonth')}
        onClick={() => show({ date: dayjs(shown).add(1, 'month').format('YYYY-MM-DD') })}
      >
        <IconChevronRight />
      </ActionIcon>
    </Group>
  );

  return (
    <Stack gap="sm">
      <Group justify="space-between" align="center" gap="xs">
        {/* On a phone the name of the page would only take a row of its own. */}
        <Title order={2} visibleFrom="sm">
          {t('calendar.title')}
        </Title>
        <Group className={classes.tools} align="center" gap="sm" wrap="nowrap">
          <LayerToggle
            on={layers.events}
            label={t('calendar.layers.events')}
            icon={<IconCalendarEvent stroke={1.8} size={16} />}
            onChange={(on) => setLayer('events', on)}
          />
          {/* The dot is the color the cards have on the calendar. */}
          <LayerToggle
            on={layers.cards}
            label={t('calendar.layers.cards')}
            icon={<span className={classes.cardDot} />}
            onChange={(on) => setLayer('cards', on)}
          />
          {/* On a phone the words do not fit; the name is still told to whoever needs it said. */}
          <Button leftSection={<IconPlus stroke={1.8} size={18} />} aria-label={t('calendar.addEvent')} onClick={addEvent}>
            <Box component="span" visibleFrom="sm">
              {t('calendar.addEvent')}
            </Box>
          </Button>
        </Group>
      </Group>

      {calendar.isError && <ErrorState message={t(errorKey(calendar.error))} onRetry={() => void calendar.refetch()} />}

      <Schedule
        layout="responsive"
        date={date}
        onDateChange={(day) => show({ date: day })}
        view={view}
        onViewChange={(next) => show({ view: toView(next) })}
        events={entries}
        locale={i18n.language}
        labels={labels}
        withAgenda
        onEventClick={openEntry}
        // A tap on a day or a time slot starts an event there. The month has no
        // time slots and the week has no days to tap: a view would only warn
        // about the handlers of the other.
        onDayClick={view === 'month' ? (day) => startEvent({ date: justDay(day) }) : undefined}
        onAllDaySlotClick={view === 'month' ? undefined : (day) => startEvent({ date: justDay(day) })}
        onTimeSlotClick={
          view === 'month'
            ? undefined
            : ({ slotStart }) => startEvent({ date: justDay(slotStart), time: slotStart.slice(11, 16) })
        }
        renderEventBody={renderEventBody}
        monthViewProps={{
          firstDayOfWeek: 1,
          maxEventsPerDay: short ? 2 : 3,
          weekdayFormat,
          scrollAreaProps: { mah: MONTH_HEIGHT },
          viewSelectProps: { views: VIEWS },
          classNames: { monthView: classes.desktop, monthViewWeek: classes.week, monthViewDay: classes.day },
        }}
        weekViewProps={{
          getCurrentTime,
          firstDayOfWeek: 1,
          weekdayFormat,
          withWeekNumber: false,
          startScrollTime: scrollTo,
          scrollAreaProps: { mah: GRID_HEIGHT },
          viewSelectProps: { views: VIEWS },
          classNames: { weekView: classes.desktop, weekViewAllDaySlotsLabel: classes.nowrap },
        }}
        dayViewProps={{
          getCurrentTime,
          startScrollTime: scrollTo,
          scrollAreaProps: { mah: GRID_HEIGHT },
          viewSelectProps: { views: VIEWS },
          classNames: { dayView: classes.desktop, dayViewSlotLabel: classes.nowrap },
        }}
        mobileMonthViewProps={{
          firstDayOfWeek: 1,
          weekdayFormat,
          selectedDate: chosen,
          onSelectedDateChange: (day) => setChosen(day ? justDay(day) : today),
          renderHeader: renderMobileHeader,
          classNames: { mobileMonthView: classes.mobile },
        }}
      />

      <EventModal target={eventTarget} onClose={closeWindows} />
      <CalendarCard cardId={cardId} onClose={closeWindows} />
    </Stack>
  );
}

type CardProps = {
  cardId: number | null;
  onClose: () => void;
};

/** A card opened from the calendar. Its window needs the board of the card, so that is loaded first. */
function CalendarCard({ cardId, onClose }: CardProps) {
  const { t } = useTranslation();
  const card = useCard(cardId);
  // The board stays asked for while the window closes and the card is gone from the address.
  const [boardId, setBoardId] = useState(0);
  if (card.data && card.data.board_id !== boardId) setBoardId(card.data.board_id);
  const board = useBoard(boardId, { enabled: boardId !== 0 });
  const failure = card.isError ? card.error : card.data && board.isError ? board.error : null;

  return <CardModal cardId={cardId} home={board.data ?? null} problem={failure ? t(errorKey(failure)) : undefined} onClose={onClose} />;
}

type LayerProps = {
  on: boolean;
  label: string;
  /** What the layer looks like on the calendar. */
  icon: ReactNode;
  onChange: (on: boolean) => void;
};

/** A layer of the calendar, switched on and off by a tap: a pill that says whether it is on. */
function LayerToggle({ on, label, icon, onChange }: LayerProps) {
  return (
    <UnstyledButton role="switch" aria-checked={on} className={`${classes.layer} ${on ? classes.layerOn : ''}`} onClick={() => onChange(!on)}>
      {icon}
      {label}
    </UnstyledButton>
  );
}
