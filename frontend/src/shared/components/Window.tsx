import { Modal, type ModalProps } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';

/**
 * A window of the app. On a computer it comes as windows do, by growing where
 * it stands. On a phone it comes up from the bottom edge, where the thumb is,
 * the way the drawer of finished cards does. A window that is not the whole
 * screen stands there as a sheet; that is style, in `theme.css`. Where the
 * system asks that nothing move, it does not travel: the theme tells Mantine.
 */
export function Window({ transitionProps, ...rest }: ModalProps) {
  const phone = useMediaQuery('(max-width: 47.99em)', false, { getInitialValueInEffect: false });
  return (
    <Modal
      {...rest}
      transitionProps={
        phone ? { transition: 'slide-up', duration: 260, timingFunction: 'ease-out', ...transitionProps } : transitionProps
      }
    />
  );
}
