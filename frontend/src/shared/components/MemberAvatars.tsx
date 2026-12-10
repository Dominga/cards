import { Avatar, Tooltip } from '@mantine/core';
import type { PublicUser } from '@/shared/api/types';
import { initials, userName } from '@/shared/lib/name';

type Props = {
  users: PublicUser[];
  /** How many faces to show before "+N". */
  max?: number;
};

/** The members of a board or a card as a row of small faces. */
export function MemberAvatars({ users, max = 4 }: Props) {
  const shown = users.slice(0, max);
  const rest = users.length - shown.length;

  return (
    <Avatar.Group spacing={6}>
      {shown.map((user) => (
        <Tooltip key={user.id} label={userName(user)} withArrow position="bottom" openDelay={300}>
          <Avatar size="sm" color="blue" name={userName(user)}>
            {initials(userName(user))}
          </Avatar>
        </Tooltip>
      ))}
      {rest > 0 && (
        <Avatar size="sm" color="gray">
          +{rest}
        </Avatar>
      )}
    </Avatar.Group>
  );
}
