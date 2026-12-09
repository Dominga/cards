import { Button, Stack, Text, Title } from '@mantine/core';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';

/** Shown for every address the router does not know. */
export function NotFoundPage() {
  const { t } = useTranslation();

  return (
    <Stack align="center" justify="center" h="100vh" gap="xs" p="md">
      <Title order={1}>404</Title>
      <Text c="dimmed">{t('errors.notFound')}</Text>
      <Button component={Link} to="/" variant="subtle" mt="sm">
        {t('common.back')}
      </Button>
    </Stack>
  );
}
