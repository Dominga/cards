import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';

// The styles of the libraries come first: where a style module and a library
// set the same thing, the module is the later word.
import '@mantine/core/styles.css';
import '@mantine/dates/styles.css';
import '@mantine/notifications/styles.css';
import '@mantine/schedule/styles.css';
import '@/app/theme.css';

import { App } from '@/app/App';
import { initI18n } from '@/app/i18n';
import { registerServiceWorker } from '@/app/pwa';

void initI18n().then(() => {
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <App />
    </StrictMode>,
  );
  void registerServiceWorker();
});
