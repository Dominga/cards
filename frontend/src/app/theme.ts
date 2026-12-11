import { createTheme } from '@mantine/core';

export const theme = createTheme({
  primaryColor: 'blue',
  fontFamily:
    '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, "Noto Sans", sans-serif',
  defaultRadius: 'md',
  // Where the system asks that nothing move, a window, a menu and a switch do not travel.
  respectReducedMotion: true,
});

/**
 * The red of what takes away, for a part of Mantine that names its color in one
 * shade for both schemes: a menu item does. This is the red of each scheme, the
 * one that reads on it.
 */
export const danger = 'var(--mantine-color-red-text)';
