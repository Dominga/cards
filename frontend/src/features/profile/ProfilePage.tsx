import { notifications } from '@mantine/notifications';
import { Alert, Button, Paper, PasswordInput, Select, Stack, TextInput, Title } from '@mantine/core';
import { useForm } from '@mantine/form';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { changeLocale, isLocale, locales } from '@/app/i18n';
import { errorKey, type ErrorKey } from '@/shared/api/errors';
import { AppearanceSection } from '@/features/profile/AppearanceSection';
import { PhoneSetup } from '@/features/profile/PhoneSetup';
import { useChangePassword, usePreferences, useSession } from '@/shared/api/queries';
import type { Preferences } from '@/shared/api/types';
import { zoneNames } from '@/shared/lib/zone';

const languageNames: Record<(typeof locales)[number], string> = { ru: 'Русский', en: 'English' };

/** What a user may change about their own account. */
export function ProfilePage() {
  const { t, i18n } = useTranslation();
  const { user } = useSession();
  const preferences = usePreferences();
  const changePassword = useChangePassword();
  const [passwordError, setPasswordError] = useState<ErrorKey | null>(null);

  // Shows the outcome of a small change as a notification; the field keeps its value either way.
  // The language switch passes a translator of its own: `t` of this render still speaks
  // the language being left.
  const save = async (changes: Preferences, translate: typeof t = t) => {
    try {
      await preferences.mutateAsync(changes);
      notifications.show({ message: translate('common.saved'), color: 'green' });
    } catch (err) {
      notifications.show({ message: translate(errorKey(err)), color: 'red' });
    }
  };

  const passwordForm = useForm({
    initialValues: { current_password: '', new_password: '', confirm: '' },
    validate: {
      current_password: (value) => (value ? null : t('common.required')),
      new_password: (value) => (value.length < 8 ? t('errors.weakPassword') : null),
      confirm: (value, values) => (value === values.new_password ? null : t('profile.errors.passwordMismatch')),
    },
  });
  const onSubmitPassword = passwordForm.onSubmit(async (values) => {
    setPasswordError(null);
    try {
      await changePassword.mutateAsync({ current_password: values.current_password, new_password: values.new_password });
      passwordForm.reset();
      notifications.show({ message: t('profile.passwordChanged'), color: 'green' });
    } catch (err) {
      setPasswordError(errorKey(err));
    }
  });

  if (!user) return null;

  return (
    <Stack gap="md" maw={640}>
      <Title order={2}>{t('profile.title')}</Title>

      <Paper withBorder p="md" radius="md">
        <Title order={3} size="sm" fw={600} mb="xs">
          {t('profile.account')}
        </Title>
        <TextInput
          label={t('profile.displayName')}
          defaultValue={user.display_name}
          onBlur={(event) => {
            const value = event.currentTarget.value.trim();
            if (value !== user.display_name) void save({ display_name: value });
          }}
        />
        <TextInput
          label={t('profile.username')}
          value={user.username}
          readOnly
          mt="sm"
          description={t('users.usernameHint')}
        />
      </Paper>

      <Paper withBorder p="md" radius="md">
        <Title order={3} size="sm" fw={600} mb="xs">
          {t('profile.language')}
        </Title>
        <Select
          label={t('profile.languageLabel')}
          data={locales.map((value) => ({ value, label: languageNames[value] }))}
          value={i18n.language}
          allowDeselect={false}
          onChange={async (value) => {
            if (!isLocale(value)) return;
            await changeLocale(value);
            await save({ locale: value }, i18n.getFixedT(value));
          }}
        />
      </Paper>

      <AppearanceSection />

      <Paper withBorder p="md" radius="md">
        <Title order={3} size="sm" fw={600} mb="xs">
          {t('profile.timeZone')}
        </Title>
        {/* A zone is named as the tz database names it: the list is long, so it can be searched. */}
        <Select
          label={t('profile.timeZoneLabel')}
          description={t('profile.timeZoneHint')}
          placeholder={t('profile.timeZoneNone')}
          data={zoneNames().map((value) => ({ value, label: value }))}
          value={user.time_zone || null}
          searchable
          clearable
          allowDeselect={false}
          nothingFoundMessage={t('profile.timeZoneNotFound')}
          onChange={(value) => void save({ time_zone: value ?? '' })}
        />
      </Paper>

      <Paper withBorder p="md" radius="md">
        <Title order={3} size="sm" fw={600} mb="xs">
          {t('profile.reminders')}
        </Title>
        <Select
          label={t('profile.remindersScope')}
          data={[
            { value: 'all', label: t('profile.remindersAll') },
            { value: 'mine', label: t('profile.remindersMine') },
          ]}
          value={user.reminders_scope}
          allowDeselect={false}
          onChange={(value) => {
            if (value === 'all' || value === 'mine') void save({ reminders_scope: value });
          }}
        />
      </Paper>

      <PhoneSetup />

      <Paper withBorder p="md" radius="md">
        <Title order={3} size="sm" fw={600} mb="xs">
          {t('profile.password')}
        </Title>
        {passwordError && (
          <Alert color="red" role="alert" mb="sm">
            {t(passwordError)}
          </Alert>
        )}
        <form onSubmit={onSubmitPassword}>
          <Stack gap="sm" maw={380}>
            <PasswordInput
              visibilityToggleButtonProps={{ 'aria-label': t('auth.showPassword') }}
              label={t('profile.currentPassword')}
              autoComplete="current-password"
              {...passwordForm.getInputProps('current_password')}
            />
            <PasswordInput
              visibilityToggleButtonProps={{ 'aria-label': t('auth.showPassword') }}
              label={t('profile.newPassword')}
              autoComplete="new-password"
              {...passwordForm.getInputProps('new_password')}
            />
            <PasswordInput
              visibilityToggleButtonProps={{ 'aria-label': t('auth.showPassword') }}
              label={t('profile.confirmPassword')}
              autoComplete="new-password"
              {...passwordForm.getInputProps('confirm')}
            />
            <Button type="submit" loading={changePassword.isPending} maw={200}>
              {t('profile.passwordSubmit')}
            </Button>
          </Stack>
        </form>
      </Paper>
    </Stack>
  );
}
