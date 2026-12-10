import { QueryClient } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import { createMemoryRouter } from 'react-router';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { App } from './App';
import { RouteError } from './RouteError';

/** Fails while rendering, as a broken page does. */
function Bomb(): never {
  throw new Error('boom');
}

function renderFailing(element: React.ReactElement) {
  const router = createMemoryRouter([{ path: '/', element, errorElement: <RouteError /> }], { initialEntries: ['/'] });
  return render(<App router={router} queryClient={new QueryClient()} />);
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('a page that fails', () => {
  it('is replaced by a way out, in the language of the family', async () => {
    // The router reports the failure to the console; that is not what is tested.
    vi.spyOn(console, 'error').mockImplementation(() => {});
    const replace = vi.fn();
    vi.stubGlobal('location', { ...window.location, replace });

    renderFailing(<Bomb />);

    expect(await screen.findByRole('heading', { name: 'Страница не открылась' })).toBeInTheDocument();
    expect(screen.queryByText('Unexpected Application Error!')).not.toBeInTheDocument();
    screen.getByText(/Попробуйте открыть её заново/);
  });
});
