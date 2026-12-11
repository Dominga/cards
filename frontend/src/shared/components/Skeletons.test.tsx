import { MantineProvider } from '@mantine/core';
import { render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';

import { Block, FieldSkeleton, Loading } from './Skeletons';

const plainMatchMedia = window.matchMedia;

/** The system asks that nothing move, or does not. */
function withReducedMotion(reduced: boolean) {
  window.matchMedia = (query: string) => {
    const list = plainMatchMedia(query);
    Object.defineProperty(list, 'matches', { value: reduced && query === '(prefers-reduced-motion: reduce)' });
    return list;
  };
}

afterEach(() => {
  window.matchMedia = plainMatchMedia;
});

describe('skeletons', () => {
  it('tell whoever cannot see the shapes that something is on its way, and keep the shapes from them', () => {
    render(
      <MantineProvider>
        <Loading>
          <Block h={14} w={100} />
          <FieldSkeleton />
        </Loading>
      </MantineProvider>,
    );

    const status = screen.getByRole('status');
    expect(status).toHaveTextContent('Загрузка…');
    expect(status.querySelector('[aria-hidden="true"]')?.children).toHaveLength(2);
  });

  it('stir, unless the system asks that nothing move', () => {
    const still = render(
      <MantineProvider>
        <Block h={14} w={100} />
      </MantineProvider>,
    );
    expect(still.container.querySelector('[data-animate]')).toBeInTheDocument();

    withReducedMotion(true);
    const moved = render(
      <MantineProvider>
        <Block h={14} w={200} />
      </MantineProvider>,
    );
    expect(moved.container.querySelector('[data-animate]')).not.toBeInTheDocument();
  });
});
