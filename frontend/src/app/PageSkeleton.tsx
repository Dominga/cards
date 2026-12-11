import { Paper, Stack } from '@mantine/core';
import { useLocation } from 'react-router';

import { UsersSkeleton } from '@/features/admin/UsersSkeleton';
import { BoardSkeleton } from '@/features/board/BoardSkeleton';
import { HomeSkeleton } from '@/features/boards/HomeSkeleton';
import { CalendarSkeleton } from '@/features/calendar/CalendarSkeleton';
import { Block, FieldSkeleton, Loading } from '@/shared/components/Skeletons';

/** A page while it is on its way: the page the address names, whole, in the places it will take. */
export function PageSkeleton() {
  const { pathname } = useLocation();
  if (pathname.startsWith('/boards/')) return <BoardSkeleton />;
  if (pathname === '/calendar') return <CalendarSkeleton />;
  if (pathname === '/admin/users') return <UsersSkeleton head />;
  // The profile, and whatever else is a page of forms as it is.
  if (pathname !== '/') return <FormSkeleton />;
  return <HomeSkeleton head />;
}

const PARTS = [0, 1, 2];

/** A page of forms, as the profile is: its name, and parts with fields in them. */
function FormSkeleton() {
  return (
    <Loading>
      <Stack gap="md" maw={640}>
        <Block h={24} w={160} mt={5} />
        {PARTS.map((part) => (
          <Paper key={part} withBorder p="md" radius="md">
            <Block h={14} w="32%" mb={12} />
            <Stack gap="sm">
              <FieldSkeleton name="20%" />
              <FieldSkeleton name="16%" />
            </Stack>
          </Paper>
        ))}
      </Stack>
    </Loading>
  );
}
