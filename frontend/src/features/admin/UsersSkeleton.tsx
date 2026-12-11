import { Group, Paper, SimpleGrid, Stack } from '@mantine/core';

import { Block, Loading } from '@/shared/components/Skeletons';

const CARDS = [0, 1, 2];

type Props = {
  /** With the name of the page, what it says of itself and its button: for while the whole page is on its way, and not the users alone. */
  head?: boolean;
};

/** The users while they are on their way: a card for each of three, where their cards will be. */
export function UsersSkeleton({ head = false }: Props) {
  return (
    <Loading>
      <Stack gap="md" maw={960}>
        {head && (
          <Group justify="space-between" align="flex-start">
            <div>
              <Block h={24} w={210} mt={5} mb={10} />
              <Block h={12} w={340} mb={8} />
              {/* On a phone the introduction takes two lines, and the button goes under it. */}
              <Block h={12} w={220} mb={8} hiddenFrom="sm" />
            </div>
            <Block h="var(--app-touch, 2.25rem)" w={229} radius="sm" />
          </Group>
        )}
        <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }}>
          {CARDS.map((card) => (
            <Paper key={card} withBorder p="md" radius="md">
              <Group justify="space-between" wrap="nowrap">
                <Group wrap="nowrap" gap="sm">
                  <Block circle w={36} h={36} />
                  <div>
                    <Block h={14} w={110} mb={8} />
                    <Block h={12} w={76} />
                  </div>
                </Group>
                <Block w={28} h={28} radius="sm" />
              </Group>
              <Block h={20} w={72} radius="xl" mt="sm" />
            </Paper>
          ))}
        </SimpleGrid>
      </Stack>
    </Loading>
  );
}
