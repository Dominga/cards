import { ActionIcon, Button, ColorInput, Divider, Group, Stack, Text, TextInput } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import { IconPlus, IconTrash } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useDeleteLabel, useSaveLabel } from '@/shared/api/boardQueries';
import type { Label } from '@/shared/api/types';
import { Confirm } from '@/shared/components/Confirm';
import { Window } from '@/shared/components/Window';
import { labelSwatches, nextLabelColor } from '@/shared/lib/color';
import { reportError } from '@/shared/lib/report';
import { useBoardActions } from '@/features/board/boardContext';

type Props = {
  opened: boolean;
  onClose: () => void;
  labels: Label[];
};

/** The labels of a board: rename, recolor, add and remove them. */
export function LabelsModal({ opened, onClose, labels }: Props) {
  const { boardId } = useBoardActions();
  const { t } = useTranslation();
  const save = useSaveLabel(boardId);
  const [name, setName] = useState('');
  const [color, setColor] = useState<string>(nextLabelColor(labels));

  const add = async () => {
    const text = name.trim();
    if (!text) return;
    setName('');
    try {
      await save.mutateAsync({ name: text, color });
    } catch (err) {
      reportError(err);
      setName(text);
    }
  };

  return (
    <Window opened={opened} onClose={onClose} title={t('labels.title')} centered size="sm" closeButtonProps={{ 'aria-label': t('common.close') }}>
      <Stack gap="xs">
        {labels.length === 0 && (
          <Text size="sm" c="dimmed">
            {t('labels.empty')}
          </Text>
        )}
        {labels.map((label) => (
          <LabelRow key={label.id} label={label} />
        ))}
        <Divider my="xs" />
        <form
          onSubmit={(event) => {
            event.preventDefault();
            void add();
          }}
        >
          <Group gap="xs" wrap="nowrap">
            <ColorInput
              size="sm"
              w={104}
              format="hex"
              withEyeDropper={false}
              swatches={labelSwatches}
              swatchesPerRow={6}
              value={color}
              onChange={setColor}
              aria-label={t('labels.color')}
            />
            <TextInput
              size="sm"
              style={{ flex: 1 }}
              maxLength={60}
              aria-label={t('labels.name')}
              placeholder={t('labels.add')}
              value={name}
              onChange={(event) => setName(event.currentTarget.value)}
            />
            <Button size="sm" type="submit" disabled={!name.trim()} loading={save.isPending} leftSection={<IconPlus size={16} />}>
              {t('common.add')}
            </Button>
          </Group>
        </form>
      </Stack>
    </Window>
  );
}

type RowProps = {
  label: Label;
};

/** One label: its color, its name and a way to remove it. */
function LabelRow({ label }: RowProps) {
  const { boardId } = useBoardActions();
  const { t } = useTranslation();
  const save = useSaveLabel(boardId);
  const remove = useDeleteLabel(boardId);
  const [name, setName] = useState(label.name);
  const [confirming, { open: openConfirm, close: closeConfirm }] = useDisclosure(false);

  const commit = async () => {
    const next = name.trim();
    if (next === label.name) return;
    try {
      await save.mutateAsync({ id: label.id, name: next, color: label.color });
    } catch (err) {
      reportError(err);
      setName(label.name);
    }
  };

  return (
    <>
      <Group gap="xs" wrap="nowrap">
        <ColorInput
          size="sm"
          w={104}
          format="hex"
          withEyeDropper={false}
          swatches={labelSwatches}
          swatchesPerRow={6}
          value={label.color}
          onChangeEnd={(color) => save.mutate({ id: label.id, name: label.name, color }, { onError: reportError })}
          aria-label={t('labels.color')}
        />
        <TextInput
          size="sm"
          style={{ flex: 1 }}
          maxLength={60}
          aria-label={t('labels.name')}
          value={name}
          onChange={(event) => setName(event.currentTarget.value)}
          onBlur={() => void commit()}
          onKeyDown={(event) => {
            if (event.key === 'Enter') void commit();
          }}
        />
        <ActionIcon variant="subtle" color="red" size="lg" aria-label={t('common.delete')} onClick={openConfirm}>
          <IconTrash size={16} />
        </ActionIcon>
      </Group>
      <Confirm
        opened={confirming}
        title={t('common.delete')}
        confirmLabel={t('common.delete')}
        danger
        pending={remove.isPending}
        onClose={closeConfirm}
        onConfirm={() =>
          remove
            .mutateAsync(label.id)
            .catch(reportError)
            .finally(closeConfirm)
        }
      >
        {t('labels.confirmDelete')}
      </Confirm>
    </>
  );
}
