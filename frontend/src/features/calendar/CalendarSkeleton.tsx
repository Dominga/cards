import { Group, Stack } from '@mantine/core';

import { Block, Loading } from '@/shared/components/Skeletons';

import classes from './CalendarPage.module.css';

/** The calendar while its page is on its way: the tools above it, and the ground its days fill. */
export function CalendarSkeleton() {
  return (
    <Loading>
      <Stack gap="sm">
        <Group justify="space-between" align="center" gap="xs">
          <Block h={24} w={120} visibleFrom="sm" />
          <Group className={classes.tools} align="center" gap="sm" wrap="nowrap">
            {/* A pill is as tall as it is when it is switched by a finger. */}
            <Block h="var(--app-touch, 2rem)" w={112} radius={16} />
            <Block h="var(--app-touch, 2rem)" w={96} radius={16} />
            {/* On a phone the button is a sign alone. */}
            <Block h="var(--app-touch, 2.25rem)" w={165} radius="sm" visibleFrom="sm" />
            <Block h="var(--app-touch, 2.25rem)" w={64} radius="sm" hiddenFrom="sm" />
          </Group>
        </Group>
        {/* A phone names its month here; on a wider screen the calendar brings its own ways from a month to a day. */}
        <Block h={16} w={120} mx="auto" hiddenFrom="sm" />
        <Group justify="space-between" visibleFrom="sm" mt={5} mb={2}>
          <Group gap={8} wrap="nowrap">
            <Block w={32} h={32} radius="md" />
            <Block w={140} h={32} radius="md" />
            <Block w={32} h={32} radius="md" />
            <Block w={70} h={32} radius="md" ml={8} />
            <Block w={84} h={32} radius="md" />
          </Group>
          <Block w={216} h={32} radius="md" />
        </Group>
        <Block className={classes.ground} radius="sm" />
      </Stack>
    </Loading>
  );
}
