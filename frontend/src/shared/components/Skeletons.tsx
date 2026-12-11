import { Skeleton, VisuallyHidden, type SkeletonProps } from '@mantine/core';
import { useReducedMotion } from '@mantine/hooks';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

import classes from './Skeletons.module.css';

/** A gray block where something is on its way. It stirs, unless the system asks that nothing move. */
export function Block(props: SkeletonProps) {
  const reduced = useReducedMotion();
  return <Skeleton animate={!reduced} {...props} />;
}

/** The gray blocks of what is on its way, and the one word about it to whoever cannot see them. */
export function Loading({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <div role="status">
      <VisuallyHidden>{t('common.loading')}</VisuallyHidden>
      {/* Nothing here is to be pointed at: the places are not the things yet. */}
      <div className={classes.places} aria-hidden="true">
        {children}
      </div>
    </div>
  );
}

type FieldProps = {
  /** The field has more than one line to write in. */
  tall?: boolean;
  /** How wide the name of the field is. */
  name?: string | number;
};

/**
 * The name of a field and the field under it, as a form has them while
 * nothing has arrived. The name takes the line a name takes; how far apart
 * two fields stand is left to the form that asks for them.
 */
export function FieldSkeleton({ tall = false, name = '32%' }: FieldProps) {
  return (
    <div>
      <Block h={12} w={name} mt={5} mb={5} />
      <Block className={tall ? classes.tall : classes.field} />
    </div>
  );
}
