import { describe, expect, it } from 'vitest';

import en from '@/locales/en.json';
import ru from '@/locales/ru.json';

/** All dictionary keys as dotted paths, in file order. */
function keysOf(value: unknown, prefix = ''): string[] {
  if (typeof value !== 'object' || value === null) return [prefix];
  return Object.entries(value).flatMap(([key, child]) => keysOf(child, prefix ? `${prefix}.${key}` : key));
}

describe('dictionaries', () => {
  it('English has exactly the keys of Russian', () => {
    expect(keysOf(en).sort()).toEqual(keysOf(ru).sort());
  });

  it('no text is left empty', () => {
    for (const dictionary of [ru, en]) {
      for (const key of keysOf(dictionary)) {
        const text = key.split('.').reduce<unknown>((node, part) => (node as Record<string, unknown>)[part], dictionary);
        expect(String(text).trim(), key).not.toBe('');
      }
    }
  });
});
