import { Group } from '@mantine/core';

import { Block, Loading } from '@/shared/components/Skeletons';

import classes from './BoardPage.module.css';

const LANES = [0, 1, 2];
const CARDS = [0, 1, 2];

/** A board while it is on its way: its name and its menu, and lanes with cards in them, where the board will stand. */
export function BoardSkeleton() {
  return (
    <Loading>
      <div className={classes.page}>
        <Group justify="space-between" align="flex-start" gap="xs" wrap="nowrap" mb="sm">
          <div className={classes.headText}>
            <Block h={24} w={180} mt={5} mb={10} />
            <Block h={12} w={240} mb={8} />
          </div>
          {/* The menu of the board: a sign in a square 44 px where a finger points, and smaller where a pointer does. */}
          <Block w={20} h={20} m={12} radius="sm" />
        </Group>
        <div className={classes.lists}>
          {LANES.map((lane) => (
            <div key={lane} className={classes.column}>
              <div className={classes.columnHead}>
                {/* The name of a list is a row a finger can take; the block stands in the middle of it. */}
                <div className={classes.columnName}>
                  <Block h={14} w="70%" />
                </div>
                <Block w={16} h={16} radius="sm" style={{ margin: 'calc((var(--app-touch, 1.875rem) - 16px) / 2)' }} />
              </div>
              <div className={classes.cards}>
                {CARDS.map((card) => (
                  <div key={card} className={classes.card}>
                    <Block h={6} w={36} mb={6} />
                    <Block h={14} w="82%" mb={6} />
                    <Block h={14} w="55%" mb={6} />
                    <Block h={18} w={76} radius="xl" />
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>
      </div>
    </Loading>
  );
}
