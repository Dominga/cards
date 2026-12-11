import { Paper, SegmentedControl, Text, Title, useMantineColorScheme } from '@mantine/core';
import { useTranslation } from 'react-i18next';

/**
 * How the app looks on this device: as the system does, or always light or dark.
 * The choice belongs to the browser, not to the account: the same person may
 * want the dark theme on a phone and the light one on a computer.
 */
export function AppearanceSection() {
  const { t } = useTranslation();
  const colorScheme = useMantineColorScheme();

  return (
    <Paper withBorder p="md" radius="md">
      <Title order={3} size="sm" fw={600} mb="xs">
        {t('profile.appearance')}
      </Title>
      <SegmentedControl
        aria-label={t('profile.appearanceLabel')}
        fullWidth
        value={colorScheme.colorScheme}
        data={[
          { value: 'auto', label: t('profile.appearanceAuto') },
          { value: 'light', label: t('profile.appearanceLight') },
          { value: 'dark', label: t('profile.appearanceDark') },
        ]}
        onChange={(value) => colorScheme.setColorScheme(value as 'auto' | 'light' | 'dark')}
      />
      <Text size="xs" c="dimmed" mt={4}>
        {t('profile.appearanceHint')}
      </Text>
    </Paper>
  );
}
