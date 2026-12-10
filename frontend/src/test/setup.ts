// The runtime import registers the matchers, the type-only one loads their types:
// TypeScript 6 does not resolve side-effect imports for declarations any more.
import '@testing-library/jest-dom/vitest';
import type {} from '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/react';
import { notifications } from '@mantine/notifications';
import i18next from 'i18next';
import { initReactI18next } from 'react-i18next';
import { afterEach } from 'vitest';

import en from '@/locales/en.json';
import ru from '@/locales/ru.json';

// jsdom has no layout: what the component libraries ask of the browser is answered plainly.
if (!window.matchMedia) {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: (query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addEventListener: () => {},
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
      dispatchEvent: () => false,
    }),
  });
}

if (!window.ResizeObserver) {
  window.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  };
}

// A growing textarea listens for fonts that finish loading; jsdom has no fonts.
if (!document.fonts) {
  Object.defineProperty(document, 'fonts', {
    configurable: true,
    value: { addEventListener: () => {}, removeEventListener: () => {} },
  });
}

Element.prototype.scrollIntoView ??= () => {};
// The calendar scrolls its grid to the morning; jsdom has no scrolling.
Element.prototype.scrollTo ??= () => {};
window.scrollTo ??= () => {};

// Tests render the real dictionaries in the default locale.
await i18next.use(initReactI18next).init({
  resources: { ru: { translation: ru }, en: { translation: en } },
  lng: 'ru',
  interpolation: { escapeValue: false },
});

afterEach(() => {
  cleanup();
  // Shown notifications outlive the component that displayed them.
  notifications.clean();
});
