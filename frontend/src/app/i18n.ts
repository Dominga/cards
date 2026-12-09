import { readStoredLocale, storeLocale } from '@/shared/lib/storage';
import i18n from 'i18next';
import en from '@/locales/en.json';
import ru from '@/locales/ru.json';
import { initReactI18next } from 'react-i18next';

/** Russian is the default locale: the app is built for a Russian-speaking family. */
export const DEFAULT_LOCALE = 'ru';
export const locales = ['ru', 'en'] as const;
export type Locale = (typeof locales)[number];

// Typing both dictionaries as the shape of the Russian one makes a missing or
// misspelled English key a compile error.
declare module 'i18next' {
  interface CustomTypeOptions {
    defaultNS: 'translation';
    resources: { ru: typeof ru; en: typeof ru };
  }
}

export function isLocale(value: string | null | undefined): value is Locale {
  return (locales as readonly string[]).includes(value ?? '');
}

/** The locale to start with: the one chosen earlier, or the default. */
export function initialLocale(): Locale {
  const stored = readStoredLocale();
  return isLocale(stored) ? stored : DEFAULT_LOCALE;
}

export async function initI18n(): Promise<void> {
  await i18n.use(initReactI18next).init({
    resources: { ru: { translation: ru }, en: { translation: en } },
    lng: initialLocale(),
    fallbackLng: DEFAULT_LOCALE,
    interpolation: { escapeValue: false },
  });
  document.documentElement.lang = i18n.language;
}

/** Switches the language and remembers the choice for the next visit. */
export async function changeLocale(locale: Locale): Promise<void> {
  await i18n.changeLanguage(locale);
  storeLocale(locale);
  document.documentElement.lang = locale;
}
