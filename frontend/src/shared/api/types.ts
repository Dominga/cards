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
