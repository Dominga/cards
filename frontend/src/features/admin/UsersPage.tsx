import {
  ActionIcon,
  Alert,
  Avatar,
  Badge,
  Button,
  Group,
  Menu,
  Paper,
  PasswordInput,
  SimpleGrid,
  Stack,
  Switch,
  Text,
  TextInput,
  Title,
} from '@mantine/core';
import { useForm } from '@mantine/form';
import { useDisclosure } from '@mantine/hooks';
import { notifications } from '@mantine/notifications';
import { IconDots, IconEdit, IconTrash, IconUserPlus } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { danger } from '@/app/theme';
import { errorKey, type ErrorKey } from '@/shared/api/errors';
import { useCreateUser, useDeleteUser, useSession, useUpdateUser, useUsers } from '@/shared/api/queries';
import type { PublicUser, UserChanges } from '@/shared/api/types';
import { ErrorState } from '@/shared/components/ErrorState';
import { Window } from '@/shared/components/Window';
import { initials } from '@/shared/lib/name';

import { UsersSkeleton } from './UsersSkeleton';

const usernamePattern = /^[a-z0-9][a-z0-9._@-]{2,63}$/;

/** The user administration; only administrators reach it. */
export function UsersPage() {
  const { t } = useTranslation();
  const users = useUsers();
  const [createOpened, { open: openCreate, close: closeCreate }] = useDisclosure(false);

  return (
    <Stack gap="md" maw={960}>
      <Group justify="space-between" align="flex-start">
        <div>
          <Title order={2}>{t('users.title')}</Title>
          <Text size="sm" c="dimmed" mt={4} maw={560}>
            {t('users.intro')}
          </Text>
        </div>
        <Button leftSection={<IconUserPlus stroke={1.8} size={18} />} onClick={openCreate}>
          {t('users.add')}
        </Button>
      </Group>

      {users.isPending && <UsersSkeleton />}
      {users.isError && <ErrorState message={t(errorKey(users.error))} onRetry={() => void users.refetch()} />}

      <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }}>
        {users.data?.users.map((user) => (
          <UserCard key={user.id} user={user} />
        ))}
      </SimpleGrid>

      <Window opened={createOpened} onClose={closeCreate} title={t('users.add')} centered size="sm" closeButtonProps={{ 'aria-label': t('common.close') }}>
        <UserForm key="new" user={null} onDone={closeCreate} />
      </Window>
    </Stack>
  );
}

/** One user: who they are, what they may do, and the actions on them. */
function UserCard({ user }: { user: PublicUser }) {
  const { t } = useTranslation();
  const { user: me } = useSession();
  const [editOpened, { open: openEdit, close: closeEdit }] = useDisclosure(false);
  const [confirmOpened, { open: openConfirm, close: closeConfirm }] = useDisclosure(false);
  const remove = useDeleteUser();

  const onDelete = async () => {
    try {
      await remove.mutateAsync(user.id);
      closeConfirm();
    } catch (err) {
      notifications.show({ message: t(errorKey(err)), color: 'red' });
    }
  };

  return (
    <Paper withBorder p="md" radius="md">
      <Group justify="space-between" align="flex-start" wrap="nowrap">
        <Group wrap="nowrap" gap="sm" style={{ minWidth: 0 }}>
          <Avatar color={user.is_admin ? 'blue' : 'gray'}>{initials(user.display_name || user.username)}</Avatar>
          <div style={{ minWidth: 0 }}>
            <Text fw={600} size="sm" truncate="end">
              {user.display_name || user.username}
            </Text>
            <Text size="sm" c="dimmed" truncate="end">
              {user.username}
            </Text>
          </div>
        </Group>
        <Menu position="bottom-end" withinPortal>
          <Menu.Target>
            <ActionIcon variant="subtle" color="gray" aria-label={t('common.edit')}>
              <IconDots size={18} />
            </ActionIcon>
          </Menu.Target>
          <Menu.Dropdown>
            <Menu.Item leftSection={<IconEdit stroke={1.8} size={16} />} onClick={openEdit}>
              {t('common.edit')}
            </Menu.Item>
            <Menu.Item color={danger} leftSection={<IconTrash stroke={1.8} size={16} />} onClick={openConfirm}>
              {t('common.delete')}
            </Menu.Item>
          </Menu.Dropdown>
        </Menu>
      </Group>

      <Group gap={6} mt="sm">
        {me?.id === user.id && <Badge variant="light">{t('users.you')}</Badge>}
        {user.is_admin && (
          <Badge variant="light" color="blue">
            {t('users.admin')}
          </Badge>
        )}
        <Badge variant="light" color={user.disabled ? 'red' : 'green'}>
          {user.disabled ? t('users.statusDisabled') : t('users.statusActive')}
        </Badge>
      </Group>

      <Window opened={editOpened} onClose={closeEdit} title={t('common.edit')} centered size="sm" closeButtonProps={{ 'aria-label': t('common.close') }}>
        <UserForm key={user.id} user={user} onDone={closeEdit} />
      </Window>

      <Window opened={confirmOpened} onClose={closeConfirm} title={t('common.delete')} centered size="sm" closeButtonProps={{ 'aria-label': t('common.close') }}>
        <Text size="sm">
          {t('users.confirmDelete', { name: user.display_name || user.username })}
        </Text>
        <Group justify="flex-end" mt="md">
          <Button variant="default" onClick={closeConfirm}>
            {t('common.cancel')}
          </Button>
          <Button color="red" loading={remove.isPending} onClick={() => void onDelete()}>
            {t('common.delete')}
          </Button>
        </Group>
      </Window>
    </Paper>
  );
}

type FormValues = {
  username: string;
  display_name: string;
  password: string;
  is_admin: boolean;
  disabled: boolean;
};

function defaults(user: PublicUser | null): FormValues {
  if (!user) {
    return { username: '', display_name: '', password: '', is_admin: false, disabled: false };
  }
  return {
    username: user.username,
    display_name: user.display_name,
    password: '',
    is_admin: user.is_admin,
    disabled: user.disabled,
  };
}

/** Creates a user when `user` is null and edits one otherwise. */
function UserForm({ user, onDone }: { user: PublicUser | null; onDone: () => void }) {
  const { t } = useTranslation();
  const create = useCreateUser();
  const update = useUpdateUser();
  const [error, setError] = useState<ErrorKey | null>(null);
  const editing = user !== null;

  const form = useForm<FormValues>({
    initialValues: defaults(user),
    validate: {
      username: (value) => {
        if (editing) return null;
        return usernamePattern.test(value.trim().toLowerCase()) ? null : t('users.errors.username');
      },
      password: (value) => {
        if (editing && value === '') return null;
        return value.length >= 8 ? null : t('errors.weakPassword');
      },
    },
  });

  const onSubmit = form.onSubmit(async (values) => {
    setError(null);
    try {
      if (user) {
        const changes: UserChanges = {
          display_name: values.display_name.trim(),
          is_admin: values.is_admin,
          disabled: values.disabled,
        };
        if (values.password) changes.password = values.password;
        await update.mutateAsync({ id: user.id, changes });
      } else {
        await create.mutateAsync({
          username: values.username.trim().toLowerCase(),
          display_name: values.display_name.trim(),
          password: values.password,
          is_admin: values.is_admin,
        });
      }
      onDone();
    } catch (err) {
      setError(errorKey(err));
    }
  });

  // The caller mounts a fresh form for every user (see the key on UserForm), so
  // the initial values and a possible error message start clean.
  return (
    <form onSubmit={onSubmit}>
      <Stack gap="sm">
        {error && (
          <Alert color="red" role="alert">
            {t(error)}
          </Alert>
        )}
        <TextInput
          label={t('users.username')}
          description={t('users.usernameHint')}
          withAsterisk
          disabled={editing}
          {...form.getInputProps('username')}
        />
        <TextInput label={t('users.displayName')} {...form.getInputProps('display_name')} />
        <PasswordInput
          visibilityToggleButtonProps={{ 'aria-label': t('auth.showPassword') }}
          label={editing ? t('users.newPassword') : t('users.password')}
          description={editing ? t('users.newPasswordHint') : undefined}
          withAsterisk={!editing}
          autoComplete="new-password"
          {...form.getInputProps('password')}
        />
        <Switch
          label={t('users.admin')}
          description={t('users.adminHint')}
          {...form.getInputProps('is_admin', { type: 'checkbox' })}
        />
        {editing && (
          <Switch
            label={t('users.disabled')}
            description={t('users.disabledHint')}
            {...form.getInputProps('disabled', { type: 'checkbox' })}
          />
        )}
        <Group justify="flex-end" mt="sm">
          <Button variant="default" onClick={onDone}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={create.isPending || update.isPending}>
            {editing ? t('common.save') : t('users.create')}
          </Button>
        </Group>
      </Stack>
    </form>
  );
}
