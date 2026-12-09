// Small wrappers over localStorage: in private mode or without consent the
// storage throws, and a remembered preference is never worth a crash.

const LOCALE_KEY = 'cards.locale';

function read(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string): void {
  try {
    window.localStorage.setItem(key, value);
  } catch {
    // Forgetting the value is the acceptable outcome.
  }
}

export function readStoredLocale(): string | null {
  return read(LOCALE_KEY);
}

export function storeLocale(locale: string): void {
  write(LOCALE_KEY, locale);
}
