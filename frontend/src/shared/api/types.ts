/** A user as the API shows it. */
export type PublicUser = {
  id: number;
  username: string;
  display_name: string;
  is_admin: boolean;
  locale: string;
  /** A zone of the tz database (Europe/Moscow); empty when the account has none. */
  time_zone: string;
  reminders_scope: 'all' | 'mine';
  disabled: boolean;
};

/** What the app needs before anything else; GET /meta answers it, with or without a session. */
export type Meta = {
  app: string;
  version: string;
  user: PublicUser | null;
  csrf?: string;
  setup_required: boolean;
  caldav_url?: string;
  max_attachment_bytes: number;
  allday_reminder: string;
};

/** The answer of a request that signs a user in. */
export type SessionResponse = {
  user: PublicUser;
  csrf: string;
};

export type SetupStatus = {
  required: boolean;
};

export type UserList = {
  users: PublicUser[];
};

export type UserChanges = {
  username?: string;
  display_name?: string;
  password?: string;
  is_admin?: boolean;
  disabled?: boolean;
};

export type Preferences = {
  display_name?: string;
  locale?: string;
  time_zone?: string;
  reminders_scope?: 'all' | 'mine';
};

/** "all" is the whole family; "members" is only the users listed as members. */
export type Visibility = 'all' | 'members';

export type Label = {
  id: number;
  name: string;
  /** #RRGGBB */
  color: string;
};

export type ChecklistItem = {
  id: number;
  text: string;
  checked: boolean;
};

export type Card = {
  id: number;
  /** The board of the card; the calendar names it so that the card can be opened from there. */
  board_id: number;
  list_id: number;
  title: string;
  description: string;
  visibility: Visibility;
  /** Dates are YYYY-MM-DD and times HH:MM; empty when unset. */
  start_date: string;
  start_time: string;
  due_date: string;
  due_time: string;
  /** How the card repeats, as the server keeps it (FREQ=WEEKLY); empty when it does not. */
  recurrence: string;
  /** The card stands among the reminders of a calendar whatever day it has. */
  in_reminders: boolean;
  /** Set while the card is completed. */
  done_at?: string;
  created_at: string;
  updated_at: string;
  /** Grows with every change; a change that names an older version is refused. */
  version: number;
  labels: Label[];
  members: PublicUser[];
  /** Only a card asked for on its own carries its checklist and its files. */
  checklist?: ChecklistItem[];
  checklist_done: number;
  checklist_total: number;
  attachment_count: number;
  attachments?: Attachment[];
};

/** A file on a card. The browser gets it at url; an image shows inside the card. */
export type Attachment = {
  id: number;
  card_id: number;
  file_name: string;
  mime_type: string;
  size: number;
  image: boolean;
  url: string;
  created_by: number;
  created_at: string;
};

export type Board = {
  id: number;
  name: string;
  description: string;
  visibility: Visibility;
  created_at: string;
  members: PublicUser[];
};

/** A list of a board in the list of boards, with how many of its cards are open for whoever asks. */
export type BoardListSummary = {
  id: number;
  name: string;
  open_cards: number;
};

/** A board in GET /boards: the board with the lists it holds. */
export type BoardListItem = Board & { lists: BoardListSummary[] };

export type BoardList = {
  id: number;
  name: string;
  cards: Card[];
};

/** GET /boards/{id}: everything the board page shows. */
export type BoardDetail = {
  board: Board;
  lists: BoardList[];
  labels: Label[];
  done: Card[];
};

export type BoardChanges = {
  name?: string;
  description?: string;
  visibility?: Visibility;
  member_ids?: number[];
};

/**
 * An event of the calendar. For an all-day event start_at and end_at are dates
 * (YYYY-MM-DD) and end_at is its last day; otherwise both are instants in UTC.
 */
export type Event = {
  id: number;
  title: string;
  notes: string;
  location: string;
  start_at: string;
  end_at: string;
  all_day: boolean;
  /** #RRGGBB; empty for the default color. */
  color: string;
  /** How many minutes before the event its reminder rings; null when it has none. */
  reminder_minutes: number | null;
  visibility: Visibility;
  members: PublicUser[];
  created_at: string;
  updated_at: string;
  /** Grows with every change; a change that names an older version is refused. */
  version: number;
};

/** The body of creating or changing an event, in the form of Event. */
export type EventChanges = {
  title: string;
  notes: string;
  location: string;
  /** Dates for an all-day event, instants with a zone otherwise. */
  start_at: string;
  end_at: string;
  all_day: boolean;
  color: string;
  reminder_minutes: number | null;
  visibility: Visibility;
  member_ids: number[];
};

/** GET /calendar: what the calendar shows over a span of days. */
export type CalendarData = {
  events: Event[];
  /** The open, dated cards that run through those days. */
  cards: Card[];
};

export type CardChanges = {
  title?: string;
  description?: string;
  visibility?: Visibility;
  start_date?: string;
  start_time?: string;
  due_date?: string;
  due_time?: string;
  /** A repeating card needs a date. */
  recurrence?: string;
  in_reminders?: boolean;
  label_ids?: number[];
  member_ids?: number[];
  version?: number;
};
