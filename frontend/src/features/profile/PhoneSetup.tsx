import { Button, List, ListItem, Paper, Text, TextInput, Title } from '@mantine/core';
import { useClipboard } from '@mantine/hooks';
import { useTranslation } from 'react-i18next';

import { useSession } from '@/shared/api/queries';
import type { Meta } from '@/shared/api/types';

/** The address a phone opens to find the calendars: the public address of the
 * server when it knows it, and the address the app is opened by otherwise. */
function caldavAddress(meta: Meta | undefined): string {
  return meta?.caldav_url ?? `${window.location.origin}/caldav/`;
}

/** Tells how to connect an iPhone: the address of the calendars and the steps of its setup. */
export function PhoneSetup() {
  const { t } = useTranslation();
  const { meta } = useSession();
  const address = caldavAddress(meta);
  const clipboard = useClipboard({ timeout: 2500 });

  return (
    <Paper withBorder p="md" radius="md">
      <Title order={3} size="sm" fw={600} mb="xs">
        {t('profile.iphone.title')}
      </Title>
      <Text size="sm" c="dimmed" mb="sm">
        {t('profile.iphone.about')}
      </Text>
      <TextInput
        label={t('profile.iphone.address')}
        value={address}
        readOnly
        rightSectionWidth="auto"
        rightSection={
          <Button size="compact-xs" variant="light" mx="xs" onClick={() => clipboard.copy(address)}>
            {clipboard.copied ? t('profile.iphone.copied') : t('profile.iphone.copy')}
          </Button>
        }
      />
      {/* The clipboard is not there on every address a page is opened by: a plain
          connection from another device leaves the copy to the reader. */}
      {clipboard.error && (
        <Text size="sm" c="red" role="alert" mt={4}>
          {t('profile.iphone.copyFailed')}
        </Text>
      )}
      <Title order={4} size="sm" fw={600} mt="md" mb="xs">
        {t('profile.iphone.stepsTitle')}
      </Title>
      <List type="ordered" spacing="xs" size="sm">
        <ListItem>{t('profile.iphone.step1')}</ListItem>
        <ListItem>{t('profile.iphone.step2')}</ListItem>
        <ListItem>{t('profile.iphone.step3')}</ListItem>
        <ListItem>
          {t('profile.iphone.step4', { calendar: t('profile.iphone.calendar'), reminders: t('profile.iphone.reminders') })}
        </ListItem>
      </List>
      <Text size="sm" c="dimmed" mt="sm">
        {t('profile.iphone.refresh')}
      </Text>
    </Paper>
  );
}
