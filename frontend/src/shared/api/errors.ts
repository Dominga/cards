import { ApiError } from './client';

// Stable error codes of the API and the i18n key that explains each of them.
const keys = {
  invalid_credentials: 'auth.errors.invalidCredentials',
  rate_limited: 'errors.rateLimited',
  invalid_token: 'setup.errors.invalidToken',
  weak_password: 'errors.weakPassword',
  invalid_username: 'users.errors.username',
  username_taken: 'users.errors.taken',
  wrong_password: 'profile.errors.wrongPassword',
  invalid_locale: 'errors.unknown',
  invalid_time_zone: 'profile.errors.timeZone',
  last_admin: 'users.errors.lastAdmin',
  forbidden: 'errors.forbidden',
  csrf: 'errors.unauthorized',
  unauthorized: 'errors.unauthorized',
  not_found: 'errors.notFound',
  conflict: 'errors.unknown',
  validation: 'errors.unknown',
  stale: 'card.errors.stale',
  last_member: 'boards.errors.lastMember',
  needs_date: 'card.repeat.needsDate',
  too_large: 'card.attachments.errors.tooLarge',
} as const;

export type ErrorKey = (typeof keys)[keyof typeof keys] | 'errors.unknown' | 'errors.network';

/** Maps a failed request to the translation key of a human explanation. */
export function errorKey(error: unknown): ErrorKey {
  if (error instanceof ApiError) {
    return keys[error.code as keyof typeof keys] ?? 'errors.unknown';
  }
  if (error instanceof TypeError) {
    return 'errors.network';
  }
  return 'errors.unknown';
}
