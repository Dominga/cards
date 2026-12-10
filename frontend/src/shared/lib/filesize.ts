import type { TFunction } from 'i18next';

const units = ['card.attachments.bytes', 'card.attachments.kb', 'card.attachments.mb'] as const;

/** The size of a file in words: in bytes, then kilobytes, then megabytes. */
export function formatSize(t: TFunction, locale: string, bytes: number): string {
  let unit = 0;
  let value = bytes;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  // A count of bytes is whole; the others need no more than one decimal.
  const number = new Intl.NumberFormat(locale, { maximumFractionDigits: unit === 0 ? 0 : 1 }).format(value);
  return `${number} ${t(units[unit])}`;
}
