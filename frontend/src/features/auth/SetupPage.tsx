import { Alert, Button, Center, Paper, PasswordInput, Stack, Text, TextInput, Title } from '@mantine/core';
import { useForm } from '@mantine/form';
import { useState } from 'react';
import { Navigate, useNavigate } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';

import { errorKey, type ErrorKey } from '@/shared/api/errors';
import { applySession, useMeta } from '@/shared/api/queries';
import { post } from '@/shared/api/client';
import type { SessionResponse } from '@/shared/api/types';

/** Creates the first administrator with the one-time token from the server log. */
export function SetupPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const meta = useMeta();
  const [error, setError] = useState<ErrorKey | null>(null);
  const [busy, setBusy] = useState(false);

  const form = useForm({
    initialValues: { token: '', username: '', display_name: '', password: '', confirm: '' },
    validateInputOnBlur: false,
    validate: {
      token: (value) => (value.trim() ? null : t('common.required')),
      username: (value) => (value.trim() ? null : t('common.required')),
      password: (value) => (value.length < 8 ? t('errors.weakPassword') : null),
      confirm: (value, values) => (value === values.password ? null : t('setup.errors.passwordMismatch')),
    },
  });

  // Once an admin exists there is nothing left to set up.
  if (meta.data && !meta.data.setup_required) {
    return <Navigate to="/" replace />;
  }

  const onSubmit = form.onSubmit(async (values) => {
    setBusy(true);
    setError(null);
    try {
      const session = await post<SessionResponse>('/setup/admin', {
        token: values.token.trim(),
        username: values.username,
        display_name: values.display_name,
        password: values.password,
      });
      applySession(queryClient, session);
      navigate('/', { replace: true });
    } catch (err) {
      setError(errorKey(err));
      setBusy(false);
    }
  });

  return (
    <Center h="100dvh" p="md" style={{ background: 'var(--mantine-color-gray-light)' }}>
      <Paper component="form" onSubmit={onSubmit} withBorder shadow="sm" p="lg" radius="md" maw={440} w="100%">
        <Stack gap="md">
          <Title order={2}>{t('setup.title')}</Title>
          <Text size="sm" c="dimmed">
            {t('setup.intro')}
          </Text>
          {error && (
            <Alert color="red" role="alert">
              {t(error)}
            </Alert>
          )}
          <TextInput label={t('setup.token')} autoComplete="off" autoFocus {...form.getInputProps('token')} />
          <TextInput
            label={t('auth.username')}
            autoComplete="username"
            description={t('users.usernameHint')}
            {...form.getInputProps('username')}
          />
          <TextInput label={t('setup.displayName')} autoComplete="name" {...form.getInputProps('display_name')} />
          <PasswordInput
            visibilityToggleButtonProps={{ 'aria-label': t('auth.showPassword') }}
            label={t('profile.newPassword')}
            autoComplete="new-password"
            {...form.getInputProps('password')}
          />
          <PasswordInput
            visibilityToggleButtonProps={{ 'aria-label': t('auth.showPassword') }}
            label={t('profile.confirmPassword')}
            autoComplete="new-password"
            {...form.getInputProps('confirm')}
          />
          <Button type="submit" loading={busy}>
            {t('setup.submit')}
          </Button>
        </Stack>
      </Paper>
    </Center>
  );
}
