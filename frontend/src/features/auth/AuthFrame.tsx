import { Center, Stack, Text } from '@mantine/core';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

/**
 * A page for somebody who is not signed in yet, the first thing the app shows
 * them: its name and what it is, above a form. The page grows rather than cut
 * the form when a screen, or the keyboard of a phone, leaves little room.
 */
export function AuthFrame({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <Center mih="100dvh" p="md" style={{ background: 'var(--app-canvas)' }}>
      <Stack align="center" gap="lg" w="100%">
        <div style={{ textAlign: 'center' }}>
          <Text fw={700} size="xl">
            {t('app.name')}
          </Text>
          <Text size="sm" c="dimmed">
            {t('app.tagline')}
          </Text>
        </div>
        {children}
      </Stack>
    </Center>
  );
}
