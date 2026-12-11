import { vi } from 'vitest';

import type { Meta, PublicUser } from '@/shared/api/types';

export const admin: PublicUser = {
  id: 1,
  username: 'admin',
  display_name: 'Alex',
  is_admin: true,
  locale: 'ru',
  time_zone: '',
  reminders_scope: 'all',
  disabled: false,
};

export const meta: Meta = {
  app: 'cards',
  version: 'test',
  user: admin,
  csrf: 'csrf-token',
  setup_required: false,
  max_attachment_bytes: 26_214_400,
  allday_reminder: '09:00',
};

export type Handler = (path: string, init: RequestInit) => Response;

/** Stands in for the API: answers the session question and hands every other request over. */
export function stubApi(onRequest?: Handler) {
  const fetchMock = vi.fn((input: string | URL | Request, init?: RequestInit) => {
    const path = String(input);
    if (path === '/api/v1/meta') return Response.json(meta);
    return onRequest?.(path, init ?? {}) ?? Response.json({});
  });
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

/**
 * A request whose answer the test keeps until it lets it go: for what a page
 * shows while something is on its way. `answer` is what the stand-in returns
 * for that request; `release` answers it.
 */
export function hold() {
  let release!: (response: Response) => void;
  const answer = new Promise<Response>((resolve) => {
    release = resolve;
  });
  return { answer: answer as unknown as Response, release: (response: Response) => release(response) };
}

/** The header a request carried, if any. */
export function headerOf(call: unknown[], name: string): string | null {
  return new Headers((call[1] as RequestInit | undefined)?.headers).get(name);
}
