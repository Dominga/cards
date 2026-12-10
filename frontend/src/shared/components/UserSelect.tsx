import { Avatar, Group, MultiSelect, type MultiSelectProps } from '@mantine/core';
import { useTranslation } from 'react-i18next';

import { useUsers } from '@/shared/api/queries';
import type { PublicUser } from '@/shared/api/types';
import { initials, userName } from '@/shared/lib/name';

type Props = Omit<MultiSelectProps, 'data'> & {
  users?: PublicUser[];
};

/** Picks users out of the active ones, with their faces. */
export function UserSelect({ users, ...props }: Props) {
  const { t } = useTranslation();
  const known = useUsers();
  const options = (users ?? known.data?.users ?? []).filter((user) => !user.disabled);

  return (
    <MultiSelect
      {...props}
      data={options.map((user) => ({ value: String(user.id), label: userName(user) }))}
      searchable
      hidePickedOptions
      maxDropdownHeight={220}
      placeholder={t('boards.members')}
      aria-label={t('boards.members')}
      renderOption={({ option }) => {
        const user = options.find((u) => String(u.id) === option.value);
        return user ? <UserOption user={user} /> : option.label;
      }}
    />
  );
}

/** A user of the list: their face and their name. */
function UserOption({ user }: { user: PublicUser }) {
  return (
    <Group gap={6} wrap="nowrap">
      <Avatar size="xs" color="blue" name={userName(user)}>
        {initials(userName(user))}
      </Avatar>
      <span>{userName(user)}</span>
    </Group>
  );
}
