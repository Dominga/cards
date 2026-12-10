import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MantineProvider } from '@mantine/core';
// The badge names a day as dayjs does in the language of the app.
import 'dayjs/locale/ru';
import { render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { admin, meta, stubApi } from '@/test/api';

import { DueBadge } from './DueBadge';

beforeEach(() => {
  stubApi();
  // Eight in the evening on 10 December 2026 by Greenwich.
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date(Date.UTC(2026, 11, 10, 20, 0, 0)));
});

afterEach(() => {
  vi.useRealTimers();
  meta.user = admin;
});

/** The badges of the days given, asked about the session as a page does. */
function show(...badges: ReactNode[]) {
  return render(
    <MantineProvider>
      <QueryClientProvider client={new QueryClient()}>
        {badges.map((badge, index) => (
          <span key={index}>{badge}</span>
        ))}
      </QueryClientProvider>
    </MantineProvider>,
  );
}

/** Shows the badges of the tenth, the eleventh and the twelfth and waits for the words they say in a zone. */
async function wordsOf(zone: string, expected: string[]): Promise<void> {
  meta.user = { ...admin, time_zone: zone };
  show(<DueBadge date="2026-12-10" />, <DueBadge date="2026-12-11" />, <DueBadge date="2026-12-12" />);
  // The text is as dayjs writes it.
  const words = () => [...document.body.querySelectorAll('.mantine-Badge-root')].map((badge) => badge.textContent);
  // The zone is known once the session has come; until then the clock of the browser counts.
  await waitFor(() => expect(words()).toEqual(expected));
}

describe('the badge of a due day', () => {
  it('counts today where the account is, ahead of Greenwich', async () => {
    // Kiritimati is fourteen hours ahead: the eleventh has begun there.
    await wordsOf('Pacific/Kiritimati', ['10 дек.', 'Сегодня', 'Завтра']);
  });

  it('counts today where the account is, behind Greenwich', async () => {
    // Baker Island is twelve hours behind: the tenth has only begun there.
    await wordsOf('Etc/GMT+12', ['Сегодня', 'Завтра', '12 дек.']);
  });

  it('shows the time of the day next to it', async () => {
    meta.user = { ...admin, time_zone: 'Pacific/Kiritimati' };
    show(<DueBadge date="2026-12-11" time="10:30" />);
    expect(await screen.findByText('Сегодня 10:30')).toBeInTheDocument();
  });
});
