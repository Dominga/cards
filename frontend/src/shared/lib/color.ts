// The colors a label can take.
export const labelPalette = [
  '#2f9e44',
  '#66a80f',
  '#f59f00',
  '#e8590c',
  '#e03131',
  '#d6336c',
  '#7048e8',
  '#1971c2',
  '#0c8599',
  '#099268',
  '#846358',
  '#868e96',
] as const;

/** The same colors as a list, for the color picker. */
export const labelSwatches: (typeof labelPalette)[number][] = [...labelPalette];

/** The names of the palette in the dictionaries, for the color buttons of an event. */
export const colorNameKeys = {
  '#2f9e44': 'event.colors.green',
  '#66a80f': 'event.colors.lime',
  '#f59f00': 'event.colors.yellow',
  '#e8590c': 'event.colors.orange',
  '#e03131': 'event.colors.red',
  '#d6336c': 'event.colors.pink',
  '#7048e8': 'event.colors.violet',
  '#1971c2': 'event.colors.blue',
  '#0c8599': 'event.colors.cyan',
  '#099268': 'event.colors.teal',
  '#846358': 'event.colors.brown',
  '#868e96': 'event.colors.gray',
} as const;

/** The color of the palette that the labels of a board have least of: for a new label. */
export function nextLabelColor(labels: { color: string }[]): string {
  const used = (color: string) => labels.filter((label) => label.color === color).length;
  return labelPalette.reduce((best, color) => (used(color) < used(best) ? color : best), labelPalette[0]);
}

function luminance(color: string): number | null {
  const n = Number.parseInt(color.slice(1), 16);
  if (color.length !== 7 || Number.isNaN(n)) return null;
  const channel = (v: number) => {
    const s = v / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * channel(n >> 16) + 0.7152 * channel((n >> 8) & 255) + 0.0722 * channel(n & 255);
}

/** White or dark text on a #RRGGBB background: whichever is easier to read. */
export function inkFor(color: string): string {
  const l = luminance(color);
  if (l === null) return '#fff';
  // The contrast with white against the contrast with the dark ink of Mantine.
  const darkInk = 0.0177;
  return 1.05 / (l + 0.05) >= (l + 0.05) / (darkInk + 0.05) ? '#fff' : '#212529';
}
