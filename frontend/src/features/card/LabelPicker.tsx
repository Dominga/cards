import { ActionIcon, Badge, Button, Group, Menu, TextInput } from '@mantine/core';
import { IconCheck, IconPlus, IconTags } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useSaveLabel, type CardChange } from '@/shared/api/boardQueries';
import type { Card, Label } from '@/shared/api/types';
import { inkFor, nextLabelColor } from '@/shared/lib/color';
import { reportError } from '@/shared/lib/report';

import classes from './CardModal.module.css';

type Props = {
  card: Card;
  /** The labels of the board, the only ones a card can carry. */
  labels: Label[];
  boardId: number;
  save: (change: CardChange) => void;
};

/** The labels of a card, and a menu that puts them on or takes them off. */
export function LabelPicker({ card, labels, boardId, save }: Props) {
  const { t } = useTranslation();
  const createLabel = useSaveLabel(boardId);
  const [name, setName] = useState('');

  // The change is built from the card as it is when the change leaves, so that
  // two labels put on one after the other do not undo each other.
  const toggle = (labelId: number) =>
    save((latest) => {
      const ids = latest.labels.map((label) => label.id);
      return { label_ids: ids.includes(labelId) ? ids.filter((id) => id !== labelId) : [...ids, labelId] };
    });

  const create = async () => {
    const text = name.trim();
    if (!text) return;
    setName('');
    try {
      const label = await createLabel.mutateAsync({ name: text, color: nextLabelColor(labels) });
      toggle(label.id);
    } catch (err) {
      reportError(err);
      setName(text);
    }
  };

  return (
    <Group gap={6}>
      {card.labels.map((label) => (
        <Badge key={label.id} className={classes.chip} style={{ background: label.color, color: inkFor(label.color) }}>
          {label.name || '#'}
        </Badge>
      ))}
      <Menu position="bottom-start" withinPortal shadow="sm">
        <Menu.Target>
          <Button
            variant="subtle"
            size="compact-xs"
            color="gray"
            leftSection={<IconTags size={14} />}
            styles={{ root: { textTransform: 'none' } }}
          >
            {card.labels.length === 0 ? t('card.labels') : t('card.labelsMore')}
          </Button>
        </Menu.Target>
        <Menu.Dropdown>
          {labels.length === 0 && <Menu.Label>{t('card.noLabels')}</Menu.Label>}
          {labels.map((label) => (
            <Menu.Item
              key={label.id}
              closeMenuOnClick={false}
              leftSection={<span className={classes.dot} style={{ background: label.color }} />}
              rightSection={card.labels.some((own) => own.id === label.id) ? <IconCheck size={14} /> : undefined}
              onClick={() => toggle(label.id)}
            >
              {label.name || ' '}
            </Menu.Item>
          ))}
          <Menu.Divider />
          <Menu.Item closeMenuOnClick={false}>
            <form
              onSubmit={(event) => {
                event.preventDefault();
                void create();
              }}
            >
              <Group gap={6} wrap="nowrap">
                <TextInput
                  size="xs"
                  autoFocus
                  maxLength={60}
                  aria-label={t('labels.name')}
                  placeholder={t('labels.add')}
                  value={name}
                  onChange={(event) => setName(event.currentTarget.value)}
                />
                <ActionIcon type="submit" variant="subtle" color="gray" aria-label={t('common.add')} disabled={!name.trim()}>
                  <IconPlus size={16} />
                </ActionIcon>
              </Group>
            </form>
          </Menu.Item>
        </Menu.Dropdown>
      </Menu>
    </Group>
  );
}
