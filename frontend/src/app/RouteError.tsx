import { Button, Stack, Text, Title } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { isRouteErrorResponse, useRouteError } from 'react-router';

/**
 * What takes the place of a page that failed to render. The router itself shows
 * a developer page in English; the family should see a way out.
 */
export function RouteError() {
  const error = useRouteError();
  const { t } = useTranslation();
  const notFound = isRouteErrorResponse(error) && error.status === 404;

  return (
    <Stack align="center" justify="center" h="100dvh" gap="xs" p="md" ta="center">
      <Title order={1}>{notFound ? '404' : t('error.title')}</Title>
      <Text c="dimmed" maw={420}>
        {notFound ? t('errors.notFound') : t('error.text')}
      </Text>
      {/* A full load starts from a clean page; the link back does not keep the broken one in history. */}
      <Button mt="sm" onClick={() => window.location.replace('/')}>
        {notFound ? t('common.back') : t('error.again')}
      </Button>
    </Stack>
  );
}
