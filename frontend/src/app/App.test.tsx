import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { App } from './App';
import { createTestRouter } from './router';

describe('App', () => {
  it('renders the start page inside the app shell', async () => {
    render(<App router={createTestRouter('/')} />);

    expect(await screen.findByRole('heading', { name: 'Доски' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Календарь' })).toHaveAttribute('href', '/calendar');
  });

  it('shows the not-found page for unknown addresses', async () => {
    render(<App router={createTestRouter('/nowhere')} />);

    expect(await screen.findByRole('heading', { name: '404' })).toBeInTheDocument();
  });
});
