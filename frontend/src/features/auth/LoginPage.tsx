import { Alert, Button, Center, Paper, PasswordInput, Stack, TextInput, Title } from '@mantine/core';
import { useForm } from '@mantine/form';
import { useEffect, useState } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';

import { errorKey, type ErrorKey } from '@/shared/api/errors';
import { useLogin, useMeta } from '@/shared/api/queries';

/** Where a signed-out user was heading before being sent to the login page. */
type LoginLocationState = { from?: string };

export function LoginPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const meta = useMeta();
  const login = useLogin();
  const [error, setError] = useState<ErrorKey | null>(null);
  const from = (location.state as LoginLocationState | null)?.from ?? '/';

  const form = useForm({ initialValues: { username: '', password: '' } });

  // Somebody is signed in already, or the server still waits for its first admin.
  useEffect(() => {
    if (meta.data?.setup_required) {
      navigate('/setup', { replace: true });
    } else if (meta.data?.user) {
      navigate(from, { replace: true });
    }
  }, [meta.data, from, navigate]);

  const onSubmit = form.onSubmit(async (values) => {
    setError(null);
    try {
      await login.mutateAsync(values);
    } catch (err) {
      setError(errorKey(err));
    }
  });

  return (
    <Center h="100dvh" p="md" style={{ background: 'var(--mantine-color-gray-light)' }}>
      <Paper component="form" onSubmit={onSubmit} withBorder shadow="sm" p="lg" radius="md" maw={380} w="100%">
        <Stack gap="md">
          <Title order={2}>{t('auth.title')}</Title>
          {error && (
            <Alert color="red" role="alert">
              {t(error)}
            </Alert>
          )}
          <TextInput
            label={t('auth.username')}
            autoComplete="username"
            autoFocus
            {...form.getInputProps('username')}
          />
          <PasswordInput
            visibilityToggleButtonProps={{ 'aria-label': t('auth.showPassword') }}
            label={t('auth.password')}
            autoComplete="current-password"
            {...form.getInputProps('password')}
          />
          <Button type="submit" loading={login.isPending}>
            {t('auth.submit')}
          </Button>
        </Stack>
      </Paper>
    </Center>
  );
}
