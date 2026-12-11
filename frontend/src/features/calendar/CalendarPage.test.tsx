import { QueryClient } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import dayjs from 'dayjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { App } from '@/app/App';
import { createTestRouter } from '@/app/router';
import { calendarRange } from '@/shared/lib/calendar';
import { browserZone } from '@/shared/lib/zone';
import type { BoardDetail, CalendarData, Card } from '@/shared/api/types';
import { calendar, dated, party, secret } from '@/test/calendar';
import { board, card, detail, fullCard } from '@/test/boards';
import { admin, meta, stubApi } from '@/test/api';

import { eventChanges, eventValues } from './eventForm';
import classes from './CalendarPage.module.css';

/** May answer a request itself; the calendar answers the rest. */
type Answer = (path: string, init: RequestInit) => Response | undefined;

/** The addresses of the GET requests sent to the API that start with path. */
function reads(fetchMock: ReturnType<typeof stubApi>, path: string): string[] {
  return fetchMock.mock.calls
    .filter(([, init]) => !init?.method || init.method === 'GET')
    .map(([url]) => String(url))
    .filter((url) => url.startsWith(path));
}

/** The requests sent with a method other than GET. */
function writes(fetchMock: ReturnType<typeof stubApi>): [string, RequestInit][] {
  return fetchMock.mock.calls.filter(([, init]) => init?.method && init.method !== 'GET') as [string, RequestInit][];
}

/** Waits for a root of the calendar and returns it as a scope to look in. */
async function scope(container: Element, className: string) {
  const root = await waitFor(() => {
    const found = container.querySelector('.' + className);
    if (!found) throw new Error('The calendar is not on the page yet');
    return found;
  });
  return within(root as HTMLElement);
}

type Fixtures = {
  /** What the calendar holds; the usual events and dated cards by default. */
  data?: CalendarData;
  /** May answer a request itself; otherwise its event is answered. */
  answer?: Answer;
};

/** Renders the calendar on a fixed day, with its events and dated cards. */
function renderCalendar(url = '/calendar', { data = calendar, answer = () => undefined }: Fixtures = {}) {
  const fetchMock = stubApi((path, init) => {
    if (path.startsWith('/api/v1/calendar')) return Response.json(data);
    const own = answer(path, init ?? {});
    if (own) return own;
    return Response.json(path === '/api/v1/events/2' ? party : path === '/api/v1/events/5' ? secret : {});
  });
  const view = render(<App router={createTestRouter(url)} queryClient={new QueryClient()} />);
  const desk = () => scope(view.container, classes.desktop);
  const phone = () => scope(view.container, classes.mobile);
  const calendarReads = () => reads(fetchMock, '/api/v1/calendar');
  return { fetchMock, desk, phone, calendarReads, container: view.container };
}

/** The time of the start or the end of an event in its window; the field of a time has no role in jsdom. */
const timeField = (dialog: HTMLElement, label: string) => within(dialog).getByLabelText(label) as HTMLInputElement;

// A zone on the clock of the browser: what an account without one speaks in.
const here = browserZone();

beforeEach(() => {
  // A Thursday in the middle of December.
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date(2026, 11, 10, 10, 0, 0));
});

afterEach(() => {
  vi.useRealTimers();
  meta.user = admin;
  vi.unstubAllGlobals();
  window.localStorage.clear();
});

describe('calendar page', () => {
  it('asks for the days of the month and shows what they hold', async () => {
    const { calendarReads, desk } = renderCalendar();

    const grid = await desk();
    expect(await grid.findByRole('button', { name: /Кино всей семьёй/ })).toBeInTheDocument();
    // The week away runs through two rows of the month.
    expect(grid.getAllByRole('button', { name: 'Отпуск' })).toHaveLength(2);
    // A card with a time is named with it, as an event with a time is.
    expect(grid.getByRole('button', { name: '10:30 Записаться к стоматологу' })).toBeInTheDocument();
    expect(calendarReads()).toEqual([`/api/v1/calendar?${new URLSearchParams(calendarRange('month', '2026-12-10', here))}`]);
  });

  it('moves to the next month and asks for its days', async () => {
    const { calendarReads, desk } = renderCalendar();
    await desk();

    await userEvent.click(screen.getByRole('button', { name: 'Вперёд' }));

    const grid = await desk();
    expect(await grid.findByRole('button', { name: 'январь 1, 2027' })).toBeInTheDocument();
    expect(calendarReads().at(-1)).toBe(`/api/v1/calendar?${new URLSearchParams(calendarRange('month', '2027-01-01', here))}`);
    expect(grid.queryByRole('button', { name: /Кино всей семьёй/ })).not.toBeInTheDocument();
  });

  it('switches a layer off and remembers it', async () => {
    const { fetchMock, desk } = renderCalendar();
    const grid = await desk();
    await grid.findByRole('button', { name: /Записаться к стоматологу/ });

    await userEvent.click(screen.getByRole('switch', { name: 'Карточки' }));

    await waitFor(() => expect(grid.queryByRole('button', { name: /Записаться к стоматологу/ })).not.toBeInTheDocument());
    expect(grid.getByRole('button', { name: /Кино всей семьёй/ })).toBeInTheDocument();
    expect(JSON.parse(window.localStorage.getItem('cards.calendarLayers') ?? 'null')).toEqual({ events: true, cards: false });
    expect(writes(fetchMock)).toEqual([]);
  });

  it('shows the agenda of the month', async () => {
    const { desk } = renderCalendar();
    const grid = await desk();
    await grid.findByRole('button', { name: /Кино всей семьёй/ });

    // The header names the agenda twice: wide and narrow.
    await userEvent.click(screen.getAllByRole('button', { name: 'Повестка' })[0]);

    // The style of the agenda capitalizes the day; its text is as dayjs writes it.
    const day = new RegExp(dayjs(party.start_at).locale('ru').format('dddd, MMMM D'), 'i');
    expect((await screen.findAllByText(day)).length).toBeGreaterThan(0);
    // An account without a zone speaks in the clock of the browser, whatever it is where the test runs.
    expect(screen.getByText(`${dayjs(party.start_at).format('HH:mm')} – ${dayjs(party.end_at).format('HH:mm')}`)).toBeInTheDocument();
  });

  it('opens an event from the calendar in its window', async () => {
    const { fetchMock, desk } = renderCalendar();
    const grid = await desk();

    await userEvent.click(await grid.findByRole('button', { name: /Кино всей семьёй/ }));

    const dialog = await screen.findByRole('dialog', { name: 'Событие' });
    expect(await within(dialog).findByRole('textbox', { name: 'Название' })).toHaveValue('Кино всей семьёй');
    expect(within(dialog).getByRole('textbox', { name: 'Место' })).toHaveValue('Кинотеатр в торговом центре');
    expect(within(dialog).getByRole('button', { name: 'Зелёный' })).toHaveAttribute('aria-pressed', 'true');
    expect(reads(fetchMock, '/api/v1/events/2')).toEqual(['/api/v1/events/2']);
  });

  it('saves the event as a whole, naming the version it is based on', async () => {
    const { fetchMock } = renderCalendar('/calendar?event=2');
    const dialog = await screen.findByRole('dialog', { name: 'Событие' });
    const title = await within(dialog).findByRole('textbox', { name: 'Название' });

    await userEvent.clear(title);
    await userEvent.type(title, 'Кино');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Сохранить' }));

    await waitFor(() => expect(writes(fetchMock)).toHaveLength(1));
    const [[path, init]] = writes(fetchMock);
    expect(path).toBe('/api/v1/events/2');
    expect(init.method).toBe('PATCH');
    const values = { ...eventValues(party, here), title: 'Кино' };
    expect(JSON.parse(String(init.body))).toEqual({ ...eventChanges(values, here), version: 3 });
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });

  it('shows the days and the times of a calendar on the clock of the zone of the account', async () => {
    // Yekaterinburg is five hours ahead of Greenwich all year.
    meta.user = { ...admin, time_zone: 'Asia/Yekaterinburg' };
    const { calendarReads, desk } = renderCalendar();
    const grid = await desk();
    await grid.findByRole('button', { name: /Кино всей семьёй/ });

    expect(calendarReads()).toEqual([`/api/v1/calendar?${new URLSearchParams(calendarRange('month', '2026-12-10', 'Asia/Yekaterinburg'))}`]);
    // The header names the agenda twice: wide and narrow.
    await userEvent.click(screen.getAllByRole('button', { name: 'Повестка' })[0]);
    // The evening at the cinema is at nine there, not at seven.
    expect(await screen.findByText('21:00 – 23:00')).toBeInTheDocument();
    expect(screen.queryByText('19:00 – 21:00')).not.toBeInTheDocument();
  });

  it('opens an event and saves it on the clock of the zone of the account', async () => {
    meta.user = { ...admin, time_zone: 'Asia/Yekaterinburg' };
    const { fetchMock } = renderCalendar('/calendar?event=2');
    const dialog = await screen.findByRole('dialog', { name: 'Событие' });
    const title = await within(dialog).findByRole('textbox', { name: 'Название' });

    expect(await waitFor(() => timeField(dialog, 'Начало: Время').value)).toBe('21:00');
    await userEvent.clear(title);
    await userEvent.type(title, 'Кино');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Сохранить' }));

    await waitFor(() => expect(writes(fetchMock)).toHaveLength(1));
    const values = { ...eventValues(party, 'Asia/Yekaterinburg'), title: 'Кино' };
    expect(JSON.parse(String(writes(fetchMock)[0][1].body))).toEqual({ ...eventChanges(values, 'Asia/Yekaterinburg'), version: 3 });
  });

  it('starts an event from a slot of the week at the moment the slot names in the zone', async () => {
    meta.user = { ...admin, time_zone: 'Asia/Yekaterinburg' };
    const { fetchMock, desk } = renderCalendar();

    await userEvent.click(await screen.findByRole('tab', { name: 'Показать неделю' }));
    const grid = await desk();
    await userEvent.click(await grid.findByRole('button', { name: 'Время 2026-12-12 19:00:00 - 20:00:00' }));

    const dialog = await screen.findByRole('dialog', { name: 'Новое событие' });
    await userEvent.type(within(dialog).getByRole('textbox', { name: 'Название' }), 'Собрание');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Добавить' }));

    await waitFor(() => expect(writes(fetchMock)).toHaveLength(1));
    const body = JSON.parse(String(writes(fetchMock)[0][1].body));
    // Seven in the evening there is two in the afternoon by Greenwich.
    expect(new Date(body.start_at).toISOString()).toBe('2026-12-12T14:00:00.000Z');
    expect(new Date(body.end_at).toISOString()).toBe('2026-12-12T15:00:00.000Z');
  });

  it('counts today where the zone of the account is', async () => {
    // Eight in the evening by Greenwich on the tenth: already the eleventh in Kiritimati.
    vi.setSystemTime(new Date(Date.UTC(2026, 11, 10, 20, 0, 0)));
    meta.user = { ...admin, time_zone: 'Pacific/Kiritimati' };
    const { calendarReads } = renderCalendar('/calendar?view=day');

    await waitFor(() => expect(calendarReads()).toHaveLength(1));
    expect(calendarReads()[0]).toBe(`/api/v1/calendar?${new URLSearchParams(calendarRange('day', '2026-12-11', 'Pacific/Kiritimati'))}`);
  });

  it('refuses an event that ends before it starts without asking the server', async () => {
    const { fetchMock } = renderCalendar('/calendar?event=2');
    const dialog = await screen.findByRole('dialog', { name: 'Событие' });

    // The evening ends at nine; starting at nine is not before it.
    fireEvent.change(await waitFor(() => timeField(dialog, 'Начало: Время')), { target: { value: '21:00' } });
    await userEvent.click(within(dialog).getByRole('button', { name: 'Сохранить' }));

    expect(await within(dialog).findByText('Окончание не может быть раньше начала.')).toBeInTheDocument();
    expect(writes(fetchMock)).toEqual([]);
  });

  it('keeps the last member of a private event', async () => {
    const { fetchMock } = renderCalendar('/calendar?event=5');
    const dialog = await screen.findByRole('dialog', { name: 'Событие' });

    // Backspace takes the last chosen member off, the way it does for everyone who has no mouse.
    await userEvent.type(await within(dialog).findByRole('combobox', { name: 'Участники' }), '{Backspace}');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Сохранить' }));

    expect(await within(dialog).findByText('У частной доски, карточки или события должен остаться хотя бы один участник.')).toBeInTheDocument();
    expect(writes(fetchMock)).toEqual([]);
  });

  it('tells about a change made by somebody else and keeps what was typed', async () => {
    const { fetchMock } = renderCalendar('/calendar?event=2', {
      answer: (path, init) =>
        path === '/api/v1/events/2' && init.method === 'PATCH'
          ? Response.json({ error: 'stale', message: 'Changed meanwhile' }, { status: 409 })
          : undefined,
    });
    const dialog = await screen.findByRole('dialog', { name: 'Событие' });
    const title = await within(dialog).findByRole('textbox', { name: 'Название' });

    await userEvent.type(title, '!');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Сохранить' }));

    expect(await screen.findByText('Кто-то изменил событие раньше вас. Если ваша версия верна, сохраните ещё раз.')).toBeInTheDocument();
    expect(title).toHaveValue('Кино всей семьёй!');
    // The event is asked for again, so that the next save is based on the version the other one left.
    await waitFor(() => expect(reads(fetchMock, '/api/v1/events/2')).toHaveLength(2));
  });

  it('deletes an event after asking', async () => {
    const { fetchMock } = renderCalendar('/calendar?event=2');
    const dialog = await screen.findByRole('dialog', { name: 'Событие' });

    await userEvent.click(await within(dialog).findByRole('button', { name: 'Удалить' }));
    const confirm = await screen.findByRole('dialog', { name: 'Удалить' });
    expect(confirm).toHaveTextContent('Удалить событие «Кино всей семьёй»?');
    await userEvent.click(within(confirm).getByRole('button', { name: 'Удалить' }));

    await waitFor(() => expect(writes(fetchMock)).toHaveLength(1));
    expect(writes(fetchMock)[0][0]).toBe('/api/v1/events/2');
    expect(writes(fetchMock)[0][1].method).toBe('DELETE');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });

  it('keeps the buttons of an event after its fields', async () => {
    renderCalendar('/calendar?event=2');
    const dialog = await screen.findByRole('dialog', { name: 'Событие' });
    const title = await within(dialog).findByRole('textbox', { name: 'Название' });

    // The bar of the buttons closes the form: a window that scrolls does it above the bar. On a phone the
    // delete button shows its icon alone; the screen reader is still told the word.
    const bar = (title.closest('form') as HTMLFormElement).lastElementChild as HTMLElement;
    expect(within(bar).getAllByRole('button').map((button) => button.textContent)).toEqual(['Удалить', 'Отмена', 'Сохранить']);
    expect(within(bar).getByRole('button', { name: 'Удалить' })).toBeInTheDocument();
  });

  it('starts an event from a time slot of the week', async () => {
    const { fetchMock, desk } = renderCalendar();

    await userEvent.click(await screen.findByRole('tab', { name: 'Показать неделю' }));
    const grid = await desk();
    // The Saturday of that week, seven in the evening.
    await userEvent.click(await grid.findByRole('button', { name: 'Время 2026-12-12 19:00:00 - 20:00:00' }));

    const dialog = await screen.findByRole('dialog', { name: 'Новое событие' });
    expect(await waitFor(() => timeField(dialog, 'Начало: Время').value)).toBe('19:00');
    expect(timeField(dialog, 'Окончание: Время').value).toBe('20:00');
    await userEvent.type(within(dialog).getByRole('textbox', { name: 'Название' }), 'Собрание');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Добавить' }));

    await waitFor(() => expect(writes(fetchMock)).toHaveLength(1));
    const [[path, init]] = writes(fetchMock);
    expect(path).toBe('/api/v1/events');
    expect(init.method).toBe('POST');
    const body = JSON.parse(String(init.body));
    expect(body).toMatchObject({ title: 'Собрание', all_day: false });
    expect(dayjs(body.start_at).format('YYYY-MM-DD HH:mm')).toBe('2026-12-12 19:00');
    expect(dayjs(body.end_at).format('YYYY-MM-DD HH:mm')).toBe('2026-12-12 20:00');
  });

  it('starts an event that lasts the whole day from a day of the month', async () => {
    const { desk } = renderCalendar();
    const grid = await desk();

    await userEvent.click(await grid.findByRole('button', { name: 'декабрь 18, 2026' }));

    const dialog = await screen.findByRole('dialog', { name: 'Новое событие' });
    expect(within(dialog).getByRole('switch', { name: 'Весь день' })).toBeChecked();
    expect(within(dialog).getByRole('button', { name: 'Начало' })).toHaveTextContent('18 дек. 2026');
    expect(within(dialog).queryByLabelText('Начало: Время')).not.toBeInTheDocument();
  });

  it('starts an event on the day chosen on the calendar of a phone', async () => {
    const { desk, phone } = renderCalendar();
    await desk();

    const handheld = await phone();
    await userEvent.click(await handheld.findByRole('button', { name: 'декабрь 18, 2026' }));
    await userEvent.click(screen.getByRole('button', { name: 'Новое событие' }));

    const dialog = await screen.findByRole('dialog', { name: 'Новое событие' });
    expect(within(dialog).getByRole('switch', { name: 'Весь день' })).toBeChecked();
    expect(within(dialog).getByRole('button', { name: 'Начало' })).toHaveTextContent('18 дек. 2026');
  });

  it('opens a card of another board on that board, never on the one before it', async () => {
    const inGarage: Card = { ...card(8, 5), board_id: 2, title: 'Помыть машину', due_date: '2026-12-19' };
    const garage: BoardDetail = { ...detail, board: { ...board, id: 2, name: 'Гараж' }, labels: [], lists: [{ id: 5, name: 'Гараж', cards: [] }] };
    const { fetchMock, desk } = renderCalendar('/calendar', {
      data: { events: [], cards: [dated, inGarage] },
      answer: (path) => {
        if (path === '/api/v1/cards/7') return Response.json({ ...fullCard, ...dated });
        if (path === '/api/v1/boards/1') return Response.json(detail);
        if (path === '/api/v1/cards/8') return Response.json(inGarage);
        if (path === '/api/v1/boards/2') return Response.json(garage);
        return undefined;
      },
    });

    const grid = await desk();
    await userEvent.click(await grid.findByRole('button', { name: '10:30 Записаться к стоматологу' }));
    let dialog = await screen.findByRole('dialog');
    // The window of the first card waits for the board of that card.
    await within(dialog).findByRole('button', { name: 'Готово' });
    expect(reads(fetchMock, '/api/v1/boards/1')).toHaveLength(1);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Закрыть' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    // The second card lies on another board: that one is asked for and shown.
    await userEvent.click(await grid.findByRole('button', { name: 'Помыть машину' }));
    dialog = await screen.findByRole('dialog');
    await within(dialog).findByRole('button', { name: 'Готово' });
    expect(reads(fetchMock, '/api/v1/boards/2')).toEqual(['/api/v1/boards/2']);
    expect(reads(fetchMock, '/api/v1/boards/1')).toHaveLength(1);
  });

  it('opens a card of the calendar in its window, with its board', async () => {
    const card = { ...fullCard, ...dated };
    const { fetchMock, desk } = renderCalendar('/calendar', {
      answer: (path) => {
        if (path === '/api/v1/cards/7') return Response.json(card);
        if (path === '/api/v1/boards/1') return Response.json(detail);
        return undefined;
      },
    });

    const grid = await desk();
    await userEvent.click(await grid.findByRole('button', { name: '10:30 Записаться к стоматологу' }));

    const dialog = await screen.findByRole('dialog');
    // The window waits for the board of the card: it offers what only a card on its board has.
    expect(await within(dialog).findByRole('button', { name: 'Готово' })).toBeInTheDocument();
    expect(within(dialog).getByRole('combobox', { name: 'Список' })).toBeInTheDocument();
    expect(reads(fetchMock, '/api/v1/cards/7')).toEqual(['/api/v1/cards/7']);
    expect(reads(fetchMock, '/api/v1/boards/1')).toEqual(['/api/v1/boards/1']);
  });

  it('names the days of the week with two letters', async () => {
    const { desk, phone, container } = renderCalendar();
    const grid = await desk();
    await grid.findByRole('button', { name: /Кино всей семьёй/ });
    await phone();

    // The style capitalizes them; the text is as dayjs writes it. Three letters ("пнд") are no way to write a day in Russian.
    const days = (root: Element) => Array.from(root.querySelectorAll('.mantine-MonthView-monthViewWeekday, .mantine-MobileMonthView-mobileMonthViewWeekday')).map((day) => day.textContent);
    expect(days(container.querySelector('.' + classes.desktop) as Element)).toEqual(['пн', 'вт', 'ср', 'чт', 'пт', 'сб', 'вс']);
    expect(days(container.querySelector('.' + classes.mobile) as Element)).toEqual(['пн', 'вт', 'ср', 'чт', 'пт', 'сб', 'вс']);
  });

  it('names the days of the week with the whole word on a computer', async () => {
    // A computer, asked before the stand-in of the setup is put aside.
    const plain = window.matchMedia;
    vi.stubGlobal('matchMedia', (query: string) => ({ ...plain(query), matches: query === '(min-width: 75em)' }));
    const { desk, container } = renderCalendar();
    const grid = await desk();
    await grid.findByRole('button', { name: /Кино всей семьёй/ });

    const days = Array.from((container.querySelector('.' + classes.desktop) as Element).querySelectorAll('.mantine-MonthView-monthViewWeekday')).map((day) => day.textContent);
    expect(days).toEqual(['понедельник', 'вторник', 'среда', 'четверг', 'пятница', 'суббота', 'воскресенье']);
  });

  it('lets the number of a day and its room from the line grow with the week on a computer', async () => {
    const { desk, container } = renderCalendar();
    const grid = await desk();
    await grid.findByRole('button', { name: /Кино всей семьёй/ });

    // A style does both, the week being what the width is measured on: the weeks and the days carry the classes of the module, six weeks of seven days.
    const root = container.querySelector('.' + classes.desktop) as Element;
    const weeks = Array.from(root.querySelectorAll('.mantine-MonthView-monthViewWeek'));
    const days = Array.from(root.querySelectorAll('.mantine-MonthView-monthViewDay'));
    expect(weeks).toHaveLength(6);
    expect(days).toHaveLength(42);
    expect(weeks.every((week) => week.classList.contains(classes.week))).toBe(true);
    expect(days.every((day) => day.classList.contains(classes.day))).toBe(true);
  });
});
