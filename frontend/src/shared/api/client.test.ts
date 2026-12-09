import { afterEach, describe, expect, it, vi } from 'vitest';

import { ApiError, api, setCsrfToken } from './client';

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

afterEach(() => {
  vi.unstubAllGlobals();
  setCsrfToken(null);
});

describe('api', () => {
  it('returns the parsed body of a successful answer', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ ok: true }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(api('/ping')).resolves.toEqual({ ok: true });
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/ping',
      expect.objectContaining({ method: 'GET', credentials: 'same-origin' }),
    );
  });

  it('sends the CSRF token with mutating requests only', async () => {
    // A Response body can be read once, so every call gets a fresh answer.
    const fetchMock = vi.fn().mockImplementation(() => Promise.resolve(jsonResponse({})));
    vi.stubGlobal('fetch', fetchMock);
    setCsrfToken('token-123');

    await api('/things');
    await api('/things', { method: 'POST', body: { name: 'x' } });

    const headersOf = (call: unknown[]): Headers => new Headers((call[1] as RequestInit | undefined)?.headers);
    expect(headersOf(fetchMock.mock.calls[0]).has('X-CSRF-Token')).toBe(false);
    expect(headersOf(fetchMock.mock.calls[1]).get('X-CSRF-Token')).toBe('token-123');
  });

  it('serializes the body as JSON and declares the content type', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({}));
    vi.stubGlobal('fetch', fetchMock);

    await api('/things', { method: 'POST', body: { name: 'x' } });

    const init = fetchMock.mock.calls[0][1] as RequestInit;
    expect(init.body).toBe(JSON.stringify({ name: 'x' }));
    expect(new Headers(init.headers).get('Content-Type')).toBe('application/json');
  });

  it('leaves FormData untouched', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({}));
    vi.stubGlobal('fetch', fetchMock);
    const form = new FormData();

    await api('/files', { method: 'POST', body: form });

    const init = fetchMock.mock.calls[0][1] as RequestInit;
    expect(init.body).toBe(form);
    expect(new Headers(init.headers).has('Content-Type')).toBe(false);
  });

  it('throws ApiError carrying the server error code and message', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(jsonResponse({ error: 'not_found', message: 'No such card' }, 404)),
    );

    const error = await api('/cards/1').catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ status: 404, code: 'not_found', message: 'No such card' });
  });

  it('falls back to the HTTP status when the body is not JSON', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(new Response('Bad Gateway', { status: 502, statusText: 'Bad Gateway' })),
    );

    const error = (await api('/x').catch((e: unknown) => e)) as ApiError;
    expect(error.code).toBe('http');
    expect(error.message).toBe('Bad Gateway');
  });
});
