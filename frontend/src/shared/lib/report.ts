import { notifications } from '@mantine/notifications';
import i18next from 'i18next';

import { errorKey } from '@/shared/api/errors';

/** Tells the user that a request failed and why, in words. */
export function reportError(error: unknown): void {
  notifications.show({ message: i18next.t(errorKey(error)), color: 'red' });
}
