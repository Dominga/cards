import { useComputedColorScheme } from '@mantine/core';

/** The color of the header in each color scheme; an attribute takes a color, not a variable. */
const barColor = { light: '#ffffff', dark: '#1a1b1e' } as const;

/**
 * The color of the browser around the page: the bars of Safari and of Chrome on
 * a phone take it. It is the color of the header, so the header looks as if it
 * went on under them. React lifts the element into the head of the document.
 */
export function ThemeColor() {
  const colorScheme = useComputedColorScheme('light');
  return <meta name="theme-color" content={barColor[colorScheme]} />;
}
