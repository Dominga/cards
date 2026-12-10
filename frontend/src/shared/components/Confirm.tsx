import { Button, Group, Loader, Modal, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';

type Props = {
  opened: boolean;
  title: string;
  children: string;
  confirmLabel: string;
  /** The wording of the destructive button. */
  danger?: boolean;
  pending?: boolean;
  onConfirm: () => void;
  onClose: () => void;
};

/** Asks before something cannot be undone. */
export function Confirm({ opened, title, children, confirmLabel, danger, pending, onConfirm, onClose }: Props) {
  const { t } = useTranslation();

  return (
    <Modal opened={opened} onClose={onClose} title={title} centered size="sm" closeButtonProps={{ 'aria-label': t('common.close') }}>
      <Text size="sm" style={{ whiteSpace: 'pre-line' }}>
        {children}
      </Text>
      <Group justify="flex-end" mt="md">
        <Button variant="default" onClick={onClose}>
          {t('common.cancel')}
        </Button>
        <Button color={danger ? 'red' : 'blue'} loading={pending} onClick={onConfirm}>
          {confirmLabel}
        </Button>
      </Group>
    </Modal>
  );
}

/** A small waiting sign for a place that has nothing to show yet. */
export function Waiting() {
  return <Loader size="sm" mih={36} />;
}
