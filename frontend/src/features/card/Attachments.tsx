import { ActionIcon, Anchor, Button, Group, SimpleGrid, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconFile, IconPaperclip, IconX } from '@tabler/icons-react';
import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useDeleteAttachment, useUploadAttachment } from '@/shared/api/boardQueries';
import { useSession } from '@/shared/api/queries';
import type { Attachment, Card } from '@/shared/api/types';
import { Confirm } from '@/shared/components/Confirm';
import { formatSize } from '@/shared/lib/filesize';
import { prepareImage } from '@/shared/lib/image';
import { reportError } from '@/shared/lib/report';

import classes from './CardModal.module.css';

type Props = {
  card: Card;
  boardId: number;
};

/** The files on a card: pictures are shown, anything else is kept to be downloaded. */
export function Attachments({ card, boardId }: Props) {
  const { t, i18n } = useTranslation();
  const { meta } = useSession();
  const upload = useUploadAttachment(boardId, card.id);
  const remove = useDeleteAttachment(boardId, card.id);
  const picker = useRef<HTMLInputElement>(null);
  // The file asked to be removed, for as long as the question is open.
  const [doomed, setDoomed] = useState<Attachment | null>(null);
  const files = card.attachments ?? [];
  const pictures = files.filter((file) => file.image);
  const others = files.filter((file) => !file.image);

  /** Sends the chosen files one by one. An image is made smaller first. */
  const add = async (chosen: FileList | null) => {
    const limit = meta?.max_attachment_bytes ?? 0;
    for (const file of Array.from(chosen ?? [])) {
      try {
        const ready = await prepareImage(file);
        if (limit && ready.size > limit) {
          notifications.show({ message: t('card.attachments.tooLarge', { limit: Math.ceil(limit / 1_048_576) }), color: 'red' });
          continue;
        }
        await upload.mutateAsync(ready);
      } catch (err) {
        reportError(err);
      }
    }
  };

  const takeOff = async () => {
    if (!doomed) return;
    try {
      await remove.mutateAsync(doomed.id);
      setDoomed(null);
    } catch (err) {
      setDoomed(null);
      reportError(err);
    }
  };

  const removeLabel = (file: Attachment) => `${t('card.attachments.remove')}: ${file.file_name}`;

  return (
    <div>
      <Group justify="space-between" mb={files.length ? 6 : 4}>
        <Text fw={500}>{t('card.attachments.title')}</Text>
        <Button
          size="compact-xs"
          variant="subtle"
          leftSection={<IconPaperclip size={14} />}
          loading={upload.isPending}
          onClick={() => picker.current?.click()}
        >
          {t('card.attachments.add')}
        </Button>
        {/* The field itself is never shown: the button opens the choice of files. */}
        <input
          ref={picker}
          type="file"
          multiple
          hidden
          aria-label={t('card.attachments.add')}
          onChange={(event) => {
            void add(event.currentTarget.files);
            // The same file can be chosen again afterwards.
            event.currentTarget.value = '';
          }}
        />
      </Group>
      {pictures.length > 0 && (
        <SimpleGrid cols={{ base: 2, sm: 3 }} spacing={8} verticalSpacing={8} mb={others.length ? 8 : 0}>
          {pictures.map((file) => (
            <div key={file.id} className={classes.picture}>
              <Anchor href={file.url} target="_blank" rel="noopener" className={classes.thumb} aria-label={file.file_name}>
                <img src={file.url} alt={file.file_name} loading="lazy" />
              </Anchor>
              <ActionIcon
                size="sm"
                color="dark"
                className={classes.takeOff}
                aria-label={removeLabel(file)}
                onClick={() => setDoomed(file)}
              >
                <IconX size={12} />
              </ActionIcon>
            </div>
          ))}
        </SimpleGrid>
      )}
      {others.length > 0 && (
        <Stack gap={2}>
          {others.map((file) => (
            <Group key={file.id} gap="xs" wrap="nowrap" className={classes.file}>
              <IconFile size={16} className={classes.fileIcon} />
              <Anchor href={file.url} className={classes.fileName}>
                {file.file_name}
              </Anchor>
              <Text size="xs" c="dimmed" className={classes.fileSize}>
                {formatSize(t, i18n.language, file.size)}
              </Text>
              <ActionIcon
                variant="subtle"
                color="gray"
                size="sm"
                className={classes.fileRemove}
                aria-label={removeLabel(file)}
                onClick={() => setDoomed(file)}
              >
                <IconX size={14} />
              </ActionIcon>
            </Group>
          ))}
        </Stack>
      )}

      <Confirm
        opened={doomed !== null}
        title={t('common.delete')}
        confirmLabel={t('common.delete')}
        danger
        pending={remove.isPending}
        onClose={() => setDoomed(null)}
        onConfirm={() => void takeOff()}
      >
        {t('card.attachments.confirmDelete', { name: doomed?.file_name ?? '' })}
      </Confirm>
    </div>
  );
}
