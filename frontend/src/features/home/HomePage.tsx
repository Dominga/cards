import { Text, Title } from '@mantine/core';
import { useTranslation } from 'react-i18next';

/** The start page: the list of boards. */
export function HomePage() {
  const { t } = useTranslation();

  return (
    <div>
      <Title order={2}>{t('nav.boards')}</Title>
      <Text c="dimmed" mt="xs">
        {t('app.tagline')}
      </Text>
    </div>
  );
}
