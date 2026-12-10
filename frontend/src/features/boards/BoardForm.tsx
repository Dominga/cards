import { Alert, Button, Group, SegmentedControl, Stack, Text, TextInput, Textarea } from '@mantine/core';
import { useForm } from '@mantine/form';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useCreateBoard, useUpdateBoard } from '@/shared/api/boardQueries';
import { errorKey, type ErrorKey } from '@/shared/api/errors';
import { useSession } from '@/shared/api/queries';
import type { Board, BoardChanges, Visibility } from '@/shared/api/types';
import { UserSelect } from '@/shared/components/UserSelect';

type Props = {
  /** The board to change; null creates one. */
  board: Board | null;
  /** Called with the board as it is after saving. */
  onSaved: (board: Board) => void;
  onCancel: () => void;
};

type FormValues = {
  name: string;
  description: string;
  visibility: Visibility;
  members: string[];
};

/** Creates a board or changes what is known about it. */
export function BoardForm({ board, onSaved, onCancel }: Props) {
  const { t } = useTranslation();
  const { user: me } = useSession();
  const create = useCreateBoard();
  // The hook needs an id even for a new board; one is never used then.
  const update = useUpdateBoard(board?.id ?? 0);
  const [error, setError] = useState<ErrorKey | null>(null);
  const editing = board !== null;

  const form = useForm<FormValues>({
    initialValues: {
      name: board?.name ?? '',
      description: board?.description ?? '',
      visibility: board?.visibility ?? 'all',
      members: board?.members.map((member) => String(member.id)) ?? (me ? [String(me.id)] : []),
    },
    validate: {
      name: (value) => (value.trim() ? null : t('common.required')),
    },
  });
  const isPrivate = form.values.visibility === 'members';

  const onSubmit = form.onSubmit(async (values) => {
    setError(null);
    const privateBoard = values.visibility === 'members';
    const changes: BoardChanges = {
      name: values.name.trim(),
      description: values.description.trim(),
      visibility: values.visibility,
    };
    // The members only matter for a private board; a private one keeps at least one.
    changes.member_ids = privateBoard ? values.members.map(Number) : [];
    if (privateBoard && changes.member_ids.length === 0) {
      setError('boards.errors.lastMember');
      return;
    }
    try {
      onSaved(board ? await update.mutateAsync(changes) : await create.mutateAsync(changes));
    } catch (err) {
      setError(errorKey(err));
    }
  });

  const setVisibility = (value: Visibility) => {
    form.setFieldValue('visibility', value);
    // Whoever makes a board private is on it first, as with a card.
    if (value === 'members' && form.values.members.length === 0 && me) {
      form.setFieldValue('members', [String(me.id)]);
    }
  };

  return (
    <form onSubmit={onSubmit}>
      <Stack gap="sm">
        {error && (
          <Alert color="red" role="alert">
            {t(error)}
          </Alert>
        )}
        <TextInput label={t('boards.name')} withAsterisk autoFocus maxLength={100} {...form.getInputProps('name')} />
        <Textarea label={t('common.description')} autosize minRows={2} maxRows={5} {...form.getInputProps('description')} />
        <SegmentedControl
          aria-label={t('boards.who')}
          fullWidth
          value={form.values.visibility}
          data={[
            { value: 'all', label: t('boards.family') },
            { value: 'members', label: t('boards.membersOnly') },
          ]}
          onChange={(value) => setVisibility(value as Visibility)}
        />
        {isPrivate && (
          <div>
            <UserSelect label={t('boards.members')} {...form.getInputProps('members')} />
            <Text size="xs" c="dimmed" mt={4}>
              {t('boards.membersHint')}
            </Text>
          </div>
        )}
        <Group justify="flex-end" mt="sm">
          <Button variant="default" onClick={onCancel}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={create.isPending || update.isPending}>
            {editing ? t('common.save') : t('common.add')}
          </Button>
        </Group>
      </Stack>
    </form>
  );
}
