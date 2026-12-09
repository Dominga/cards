import { Alert, Button } from '@mantine/core';
import { useTranslation } from 'react-i18next';

type Props = {
  message?: string;
  onRetry?: () => void;
};

/** A message with a retry button for a request that failed and has nothing to show. */
export function ErrorState({ message, onRetry }: Props) {
  const { t } = useTranslation();
  return (
    <Alert color="red" title={message ?? t('errors.unknown')} role="alert">
      {onRetry && (
        <Button variant="outline" size="xs" mt="sm" onClick={onRetry}>
          {t('common.retry')}
        </Button>
      )}
    </Alert>
  );
}
