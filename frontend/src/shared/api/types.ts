/** A user as the API shows it. */
export type PublicUser = {
  id: number;
  username: string;
  display_name: string;
  is_admin: boolean;
  locale: string;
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
  list_id: number;
  title: string;
  description: string;
  visibility: Visibility;
  /** Dates are YYYY-MM-DD and times HH:MM; empty when unset. */
  start_date: string;
  start_time: string;
  due_date: string;
  due_time: string;
  /** Set while the card is completed. */
  done_at?: string;
  created_at: string;
  updated_at: string;
  /** Grows with every change; a change that names an older version is refused. */
  version: number;
  labels: Label[];
  members: PublicUser[];
  /** Only a card asked for on its own carries its checklist. */
  checklist?: ChecklistItem[];
  checklist_done: number;
  checklist_total: number;
};

export type Board = {
  id: number;
  name: string;
  description: string;
  visibility: Visibility;
  created_at: string;
  members: PublicUser[];
};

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

export type CardChanges = {
  title?: string;
  description?: string;
  visibility?: Visibility;
  start_date?: string;
  start_time?: string;
  due_date?: string;
  due_time?: string;
  label_ids?: number[];
  member_ids?: number[];
  version?: number;
};
