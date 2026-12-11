import { Group, Stack } from '@mantine/core';

import { Block, Loading } from '@/shared/components/Skeletons';

import classes from './HomePage.module.css';

/** How wide the name and the description of each row are, in a hundredth of the row. */
const WIDTHS = [
  [38, 64],
  [52, 40],
  [30, 58],
];

type Props = {
  /** With the name of the page and its button above the rows: for while the whole page is on its way, and not the boards alone. */
  head?: boolean;
};

/** The start page while it is on its way: the boards as rows, each in its place. */
export function HomeSkeleton({ head = false }: Props) {
  return (
    <Loading>
      <Stack gap="md" maw={960}>
        {head && (
          <Group justify="space-between" align="flex-start">
            <div>
              <Block h={24} w={72} mt={5} mb={10} />
              <Block h={12} w={200} mb={8} />
            </div>
            <Block h="var(--app-touch, 2.25rem)" w={146} radius="sm" />
          </Group>
        )}
        <Stack gap="xs">
          {WIDTHS.map(([name, description], row) => (
            <div key={row} className={classes.row}>
              <Block w={12} h={18} className={classes.grip} />
              <div className={classes.text}>
                <Block h={16} w={`${name}%`} mb={4} />
                <Block h={14} w={`${description}%`} />
                {/* What the board holds: a list with how many of its cards are open, and who is on the board. */}
                <div className={classes.foot}>
                  <div className={classes.lists}>
                    <Block h={24} w={72} radius="sm" />
                    <Block h={24} w={64} radius="sm" />
                    <Block h={24} w={88} radius="sm" />
                  </div>
                  <Block circle w={26} h={26} className={classes.members} />
                </div>
              </div>
              {/* The menu of the board: a sign in a square 44 px where a finger points. */}
              <Block w={28} h={28} radius="sm" m="calc((var(--app-touch, 1.875rem) - 1.75rem) / 2)" />
            </div>
          ))}
        </Stack>
      </Stack>
    </Loading>
  );
}
