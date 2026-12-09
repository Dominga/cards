import { Button, Paper, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';

import { updateNow, usePwaStore } from '@/app/pwa';

import classes from './UpdateBanner.module.css';

/** Asks to reload when a new version of the app has been downloaded. */
export function UpdateBanner() {
  const needRefresh = usePwaStore((state) => state.needRefresh);
  const dismiss = usePwaStore((state) => state.dismiss);
  const { t } = useTranslation();

  if (!needRefresh) return null;

  return (
    <Paper className={classes.banner} shadow="sm" withBorder role="alert" p="sm">
      <Text size="sm" className={classes.text}>
        {t('pwa.updateAvailable')}
      </Text>
      <Button size="compact-sm" onClick={() => void updateNow()}>
        {t('pwa.update')}
      </Button>
      <Button size="compact-sm" variant="subtle" onClick={dismiss}>
        {t('pwa.later')}
      </Button>
    </Paper>
  );
}
