import { QueryClient } from '@tanstack/react-query';
import dayjs from 'dayjs';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { App } from '@/app/App';
import { createTestRouter } from '@/app/router';
import cardClasses from '@/features/card/CardModal.module.css';
import type { Attachment, Card } from '@/shared/api/types';
import { card, detail, fullCard } from '@/test/boards';
import { headerOf, hold, meta, stubApi } from '@/test/api';

/** Answers GET /cards/1 with the card, and every other request with an empty object. */
function renderBoard(cardAnswer: Card = fullCard) {
  const fetchMock = stubApi((path) => {
    if (path === '/api/v1/boards/1') return Response.json(detail);
    if (path === '/api/v1/cards/1') return Response.json(cardAnswer);
    return Response.json({});
  });
  render(<App router={createTestRouter('/boards/1')} queryClient={new QueryClient()} />);
  return fetchMock;
}

/** Every request the page sent that changes something. */
function writes(fetchMock: ReturnType<typeof stubApi>) {
  return fetchMock.mock.calls.filter(([, init]) => init?.method && init.method !== 'GET') as [string, RequestInit][];
}

/** The one request the page sent with a method other than GET. */
async function waitForWrite(fetchMock: ReturnType<typeof stubApi>) {
  await waitFor(() => {
    expect(writes(fetchMock).length).toBeGreaterThan(0);
  });
  return writes(fetchMock)[0];
}

/** The window of the first card of the board, once it is open. */
async function openCard(title = 'Карточка 1') {
  await userEvent.click(await screen.findByText(title));
  return screen.findByRole('dialog');
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('board page', () => {
  it('opens a card on its name: the window is named after the card, and the focus stands on that name', async () => {
    renderBoard();

    await userEvent.click(await screen.findByText('Карточка 1'));

    const dialog = await screen.findByRole('dialog');
    expect(dialog).toHaveAccessibleName('Карточка 1');
    await waitFor(() => expect(document.activeElement).toHaveTextContent('Карточка 1'));
    // No control of the window is run into.
    expect(within(dialog).queryByRole('button', { name: 'Метка' })).not.toHaveFocus();
  });

  it('shows the places of a board while the board is on its way', async () => {
    const board = hold();
    stubApi((path) => (path === '/api/v1/boards/1' ? board.answer : Response.json({})));
    render(<App router={createTestRouter('/boards/1')} queryClient={new QueryClient()} />);

    // The frame is there, with the ways around; the board itself is not yet.
    const tabs = await screen.findByRole('contentinfo');
    expect(within(tabs).getByRole('link', { name: 'Доски' })).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('Загрузка…');
    expect(screen.queryByRole('button', { name: 'Добавить список' })).not.toBeInTheDocument();

    board.release(Response.json(detail));
    expect(await screen.findByRole('heading', { name: 'Семья' })).toBeInTheDocument();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('shows the places of a card in its window while the card is on its way', async () => {
    const card = hold();
    stubApi((path) => {
      if (path === '/api/v1/boards/1') return Response.json(detail);
      if (path === '/api/v1/cards/1') return card.answer;
      return Response.json({});
    });
    render(<App router={createTestRouter('/boards/1')} queryClient={new QueryClient()} />);

    await userEvent.click(await screen.findByText('Карточка 1'));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('status')).toHaveTextContent('Загрузка…');
    expect(within(dialog).queryByRole('button', { name: 'Готово' })).not.toBeInTheDocument();

    card.release(Response.json(fullCard));
    expect(await within(dialog).findByText('Купить всё по списку')).toBeInTheDocument();
    expect(within(dialog).queryByRole('status')).not.toBeInTheDocument();
  });

  it('shows the lists side by side with their cards', async () => {
    renderBoard();

    expect(await screen.findByRole('heading', { name: 'Семья' })).toBeInTheDocument();
    expect(screen.getByText('Покупки')).toBeInTheDocument();
    expect(screen.getByText('Дом')).toBeInTheDocument();
    expect(screen.getByText('Карточка 1')).toBeInTheDocument();
    expect(screen.getByText('Карточка 5')).toBeInTheDocument();
  });

  it('adds a list from the end of the board', async () => {
    const fetchMock = renderBoard();

    await userEvent.click(await screen.findByRole('button', { name: 'Добавить список' }));
    await userEvent.type(screen.getByRole('textbox', { name: 'Название списка' }), 'Дела{enter}');

    const [path, init] = await waitForWrite(fetchMock);
    expect(path).toBe('/api/v1/boards/1/lists');
    expect(init.body).toBe(JSON.stringify({ name: 'Дела' }));
  });

  it('opens a card in its window and completes it from there', async () => {
    // The server answers the completion with the card as it is afterwards.
    // The server keeps the card as it is: asked again later, it is still done.
    let current = fullCard;
    const fetchMock = renderBoard();
    fetchMock.mockImplementation((input: string | URL | Request) => {
      const path = String(input);
      if (path === '/api/v1/cards/1/done') current = { ...fullCard, done_at: '2026-12-10T12:00:00Z', version: 2 };
      if (path === '/api/v1/cards/1') return Response.json(current);
      return Response.json(path === '/api/v1/boards/1' ? detail : path === '/api/v1/meta' ? meta : {});
    });

    await userEvent.click(await screen.findByText('Карточка 1'));

    const dialog = await screen.findByRole('dialog');
    expect(await within(dialog).findByText('Купить всё по списку')).toBeInTheDocument();
    expect(within(dialog).getByRole('textbox', { name: 'Хлеб' })).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Метка' })).toBeInTheDocument();

    await userEvent.click(within(dialog).getByRole('button', { name: 'Готово' }));
    const [path, init] = await waitForWrite(fetchMock);
    expect(path).toBe('/api/v1/cards/1/done');
    expect(init.method).toBe('POST');

    // The window says that the card is done and no longer offers to move it.
    // Two ways back are offered: in the note and at the bottom of the window.
    await waitFor(() => expect(within(dialog).getAllByRole('button', { name: 'Вернуть на доску' })).toHaveLength(2));
    // The day is counted on the clock of the browser: an account without a zone speaks in it, whatever it is where the test runs.
    expect(within(dialog).getByText(`Выполнено ${dayjs('2026-12-10T12:00:00Z').locale('ru').format('D MMM')}`)).toBeInTheDocument();
    expect(within(dialog).getByRole('combobox', { name: 'Список' })).toBeDisabled();
  });

  it('reads a card in one column on a phone, and keeps its action in sight', async () => {
    renderBoard();
    const dialog = await openCard();
    const done = await within(dialog).findByRole('button', { name: 'Готово' });

    // What a card says, its properties, its files and its checklist: the properties in a box of their own, the rest in a box that is no box
    // on a phone, so that the description can be moved ahead of the properties by its style. A tablet and a computer make that box the
    // column beside the properties.
    const columns = dialog.querySelector('.' + cardClasses.columns) as HTMLElement;
    const [properties, rest] = Array.from(columns.children);
    expect(properties.classList.contains(cardClasses.properties)).toBe(true);
    expect(rest.classList.contains(cardClasses.rest)).toBe(true);
    const [description, files, checklist] = Array.from(rest.children);
    expect(description.classList.contains(cardClasses.description)).toBe(true);
    expect(files.textContent).toContain('Вложения');
    expect(checklist.textContent).toContain('Чеклист');

    // The bar of the action closes what the window scrolls, on a phone and on a computer alike.
    const scrolled = done.closest('.mantine-Modal-body') as HTMLElement;
    expect(scrolled.lastElementChild).toBe(done.parentElement);
  });

  it('puts a card without a day among the reminders, and takes it out again', async () => {
    // The window shows the card as the server keeps it: it answers every change with the card.
    let current: Card = fullCard;
    const fetchMock = stubApi((path, init) => {
      if (path === '/api/v1/cards/1') {
        if (init.method === 'PATCH') current = { ...current, ...JSON.parse(init.body as string) };
        return Response.json(current);
      }
      return Response.json(path === '/api/v1/boards/1' ? detail : {});
    });
    render(<App router={createTestRouter('/boards/1')} queryClient={new QueryClient()} />);
    const dialog = await openCard();

    // A card without a day is told what the switch does.
    const toggle = await within(dialog).findByRole('switch', { name: 'В Напоминаниях на iPhone' });
    expect(toggle).not.toBeChecked();
    expect(within(dialog).getByText('Карточка будет в Напоминаниях у всех, кто её видит, — даже без срока.')).toBeInTheDocument();

    await userEvent.click(toggle);
    await waitFor(() => expect(toggle).toBeChecked());
    let [path, init] = writes(fetchMock)[0];
    expect([path, init.method, init.body]).toEqual(['/api/v1/cards/1', 'PATCH', JSON.stringify({ in_reminders: true, version: 1 })]);

    await userEvent.click(toggle);
    await waitFor(() => expect(toggle).not.toBeChecked());
    expect(writes(fetchMock)).toHaveLength(2);
    [path, init] = writes(fetchMock)[1];
    expect([path, init.method, init.body]).toEqual(['/api/v1/cards/1', 'PATCH', JSON.stringify({ in_reminders: false, version: 1 })]);
  });

  it('says why a card with a day is among the reminders with the switch off', async () => {
    renderBoard({ ...fullCard, due_date: '2026-12-12' });
    await userEvent.click(await screen.findByText('Карточка 1'));
    const dialog = await screen.findByRole('dialog');

    expect(within(dialog).getByRole('switch', { name: 'В Напоминаниях на iPhone' })).not.toBeChecked();
    expect(await within(dialog).findByText('Карточка со сроком и так в Напоминаниях — по настройке «Показывать в Напоминаниях» в профиле.')).toBeInTheDocument();
  });

  it('marks a card that stands among the reminders on the board', async () => {
    const lists = detail.lists.map((list, at) => (at === 0 ? { ...list, cards: [{ ...list.cards[0], in_reminders: true }, ...list.cards.slice(1)] } : list));
    stubApi((path) => Response.json(path === '/api/v1/boards/1' ? { ...detail, lists } : path === '/api/v1/cards/1' ? fullCard : {}));
    render(<App router={createTestRouter('/boards/1')} queryClient={new QueryClient()} />);

    // One card of the board stands among the reminders, and it is the one that says so.
    expect(await screen.findByRole('img', { name: 'В Напоминаниях' })).toBeInTheDocument();
    expect(screen.getAllByRole('img', { name: 'В Напоминаниях' })).toHaveLength(1);
  });

  it('refuses to take the last member off a private card without asking the server', async () => {
    const privateCard: Card = { ...fullCard, visibility: 'members' };
    const fetchMock = renderBoard(privateCard);

    await userEvent.click(await screen.findByText('Карточка 1'));
    const dialog = await screen.findByRole('dialog');
    // Backspace takes the last chosen member off, the way it does for everyone who has no mouse.
    await userEvent.type(await within(dialog).findByRole('combobox', { name: 'Участники' }), '{Backspace}');

    expect(await screen.findByText('У частной доски, карточки или события должен остаться хотя бы один участник.')).toBeInTheDocument();
    expect(writes(fetchMock)).toEqual([]);
  });

  it('makes a card repeat, saving every change of the rule as it is made', async () => {
    // 2026-12-10 is a Thursday.
    let current: Card = { ...fullCard, due_date: '2026-12-10' };
    const fetchMock = stubApi((path, init) => {
      if (path === '/api/v1/cards/1') {
        if (init.method === 'PATCH') current = { ...current, ...JSON.parse(init.body as string) };
        return Response.json(current);
      }
      return Response.json(path === '/api/v1/boards/1' ? detail : path === '/api/v1/meta' ? meta : {});
    });
    render(<App router={createTestRouter('/boards/1')} queryClient={new QueryClient()} />);
    const dialog = await openCard();

    await userEvent.click(await within(dialog).findByRole('combobox', { name: 'Повторяется' }));
    await userEvent.click(await screen.findByRole('option', { name: 'Каждую неделю', hidden: true }));
    await waitFor(() => expect(current.recurrence).toBe('FREQ=WEEKLY'));

    // The day of the card counts as chosen; another day joins it.
    expect(within(dialog).getByRole('button', { name: 'четверг' })).toHaveAttribute('aria-pressed', 'true');
    await userEvent.click(within(dialog).getByRole('button', { name: 'понедельник' }));
    await waitFor(() => expect(current.recurrence).toBe('FREQ=WEEKLY;BYDAY=MO,TH'));

    // The interval is saved once the field is left.
    const interval = within(dialog).getByLabelText('Интервал');
    await userEvent.clear(interval);
    await userEvent.type(interval, '2{tab}');
    await waitFor(() => expect(current.recurrence).toBe('FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH'));

    // The last day off leaves a rule that follows the day of the card.
    await userEvent.click(within(dialog).getByRole('button', { name: 'четверг' }));
    await userEvent.click(within(dialog).getByRole('button', { name: 'понедельник' }));
    await waitFor(() => expect(current.recurrence).toBe('FREQ=WEEKLY;INTERVAL=2'));
    expect(within(dialog).getByRole('button', { name: 'четверг' })).toHaveAttribute('aria-pressed', 'true');

    // Every change names the version of the card it is based on.
    for (const [, init] of writes(fetchMock)) {
      expect(JSON.parse(init.body as string)).toMatchObject({ version: 1 });
    }
  });

  it('refuses to make a card repeat that has no date', async () => {
    const fetchMock = renderBoard(fullCard);
    const dialog = await openCard();

    await userEvent.click(await within(dialog).findByRole('combobox', { name: 'Повторяется' }));
    await userEvent.click(await screen.findByRole('option', { name: 'Каждый день', hidden: true }));

    expect(await screen.findByText('Повторяющейся карточке нужна дата.')).toBeInTheDocument();
    expect(writes(fetchMock)).toEqual([]);
  });

  it('refuses to take the date off a repeating card, and keeps the day in the field', async () => {
    const fetchMock = renderBoard({ ...fullCard, due_date: '2026-12-10', recurrence: 'FREQ=MONTHLY' });
    const dialog = await openCard();

    await userEvent.click(within(dialog).getByRole('button', { name: 'Очистить' }));

    expect(await screen.findByText('Повторяющейся карточке нужна дата.')).toBeInTheDocument();
    expect(writes(fetchMock)).toEqual([]);
    expect(within(dialog).getByRole('button', { name: 'Срок' })).toHaveTextContent('10 дек. 2026');
  });

  it('shows the files of a card, adds one and takes another off', async () => {
    const picture: Attachment = {
      id: 1,
      card_id: 1,
      file_name: 'фасад.jpg',
      mime_type: 'image/jpeg',
      size: 2_097_152,
      image: true,
      url: '/api/v1/attachments/1?v=0123456789abcdef0123456789abcdef',
      created_by: 1,
      created_at: '2026-12-10T09:00:00Z',
    };
    const paper: Attachment = {
      ...picture,
      id: 2,
      file_name: 'смета.pdf',
      mime_type: 'application/pdf',
      size: 153_600,
      image: false,
      url: '/api/v1/attachments/2?v=ffffffffffffffffffffffffffffffff',
    };
    let current: Card = { ...fullCard, attachment_count: 2, attachments: [picture, paper] };
    const fetchMock = stubApi((path, init) => {
      if (path === '/api/v1/cards/1' && init.method === 'PATCH') current = { ...current, ...JSON.parse(init.body as string) };
      if (path === '/api/v1/cards/1/attachments' && init.method === 'POST') {
        const added: Attachment = {
          ...picture,
          id: 3,
          file_name: ((init.body as FormData).get('file') as File).name,
          mime_type: 'text/plain',
          size: 5,
          image: false,
          url: '/api/v1/attachments/3?v=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        };
        current = { ...current, attachment_count: 3, attachments: [...current.attachments!, added] };
        return Response.json(added);
      }
      if (path === '/api/v1/attachments/2' && init.method === 'DELETE') {
        current = { ...current, attachment_count: current.attachment_count - 1, attachments: current.attachments!.filter((a) => a.id !== 2) };
        return new Response(null, { status: 204 });
      }
      if (path === '/api/v1/cards/1') return Response.json(current);
      return Response.json(path === '/api/v1/boards/1' ? detail : path === '/api/v1/meta' ? meta : {});
    });
    render(<App router={createTestRouter('/boards/1')} queryClient={new QueryClient()} />);
    const dialog = await openCard();

    // A picture is shown; anything else is a link with its size.
    expect(await within(dialog).findByRole('img', { name: 'фасад.jpg' })).toHaveAttribute('src', picture.url);
    expect(within(dialog).getByRole('link', { name: 'смета.pdf' })).toHaveAttribute('href', paper.url);
    expect(within(dialog).getByText('150 КБ')).toBeInTheDocument();

    // The button opens the choice of files; a file that is not a picture goes up as it is.
    const file = new File(['hello'], 'заметка.txt', { type: 'text/plain' });
    await userEvent.upload(within(dialog).getByLabelText('Прикрепить'), file);
    await waitFor(() => expect(current.attachment_count).toBe(3));
    const [path, init] = writes(fetchMock)[0];
    expect(path).toBe('/api/v1/cards/1/attachments');
    expect(init.body).toBeInstanceOf(FormData);
    expect((init.body as FormData).get('file')).toBe(file);
    expect(headerOf(writes(fetchMock)[0], 'X-CSRF-Token')).toBe('csrf-token');
    expect(await within(dialog).findByRole('link', { name: 'заметка.txt' })).toBeInTheDocument();

    // A file is taken off after a question.
    await userEvent.click(within(dialog).getByRole('button', { name: 'Удалить файл: смета.pdf' }));
    const question = await screen.findByText('Удалить файл «смета.pdf»?');
    // The question is asked in a window of its own, over the window of the card.
    await userEvent.click(within(question.closest('[role="dialog"]') as HTMLElement).getByRole('button', { name: 'Удалить' }));
    await waitFor(() => expect(current.attachment_count).toBe(2));
    expect(writes(fetchMock).map(([path]) => path)).toEqual(['/api/v1/cards/1/attachments', '/api/v1/attachments/2']);
    await waitFor(() => expect(within(dialog).queryByRole('link', { name: 'смета.pdf' })).not.toBeInTheDocument());
  });

  it('tells on a card of the board that it repeats and carries files', async () => {
    stubApi((path) => {
      if (path === '/api/v1/boards/1') {
        return Response.json({
          ...detail,
          lists: [{ ...detail.lists[0], cards: [card(1, 1), { ...card(2, 1), recurrence: 'FREQ=WEEKLY;INTERVAL=2', attachment_count: 3 }] }, detail.lists[1]],
        });
      }
      return Response.json({});
    });
    render(<App router={createTestRouter('/boards/1')} queryClient={new QueryClient()} />);

    const repeating = (await screen.findByText('Карточка 2')).closest('[data-rfd-draggable-id="card-2"]') as HTMLElement;
    expect(await within(repeating).findByRole('img', { name: 'Каждые 2 нед.' })).toBeInTheDocument();
    expect(within(repeating).getByText('3')).toBeInTheDocument();
    // The card next to it has neither.
    const plain = screen.getByText('Карточка 1').closest('[data-rfd-draggable-id="card-1"]') as HTMLElement;
    expect(within(plain).queryByRole('img')).not.toBeInTheDocument();
    expect(within(plain).queryByText(/^\d+$/)).not.toBeInTheDocument();
  });
});
