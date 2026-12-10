import { DatePickerInput, TimeInput } from '@mantine/dates';
import { useTranslation } from 'react-i18next';

import { useDraft } from '@/shared/lib/useDraft';

type Props = {
  label: string;
  value: string;
  onChange: (value: string) => void;
};

/** A day of the card, as YYYY-MM-DD. Choosing a day saves it. */
export function DateField({ label, value, onChange }: Props) {
  const { i18n } = useTranslation();
  return (
    <DatePickerInput
      label={label}
      locale={i18n.language}
      valueFormat="D MMM YYYY"
      value={value || null}
      onChange={(next) => onChange(next ?? '')}
      clearable
      allowDeselect={false}
      // In its own layer, so that the calendar is not cut off by the window of the card.
      popoverProps={{ withinPortal: true, shadow: 'md', returnFocus: false }}
    />
  );
}

/** The time of that day, as HH:MM. It is saved when the field loses focus. */
export function TimeField({ label, value, onChange, disabled }: Props & { disabled?: boolean }) {
  const time = useDraft(value);
  const commit = () => {
    time.onBlur();
    const next = time.draft.trim();
    if (next !== value) onChange(next);
  };

  return (
    <TimeInput
      label={label}
      disabled={disabled}
      value={time.draft}
      onChange={(event) => time.setDraft(event.currentTarget.value)}
      onFocus={time.onFocus}
      onBlur={commit}
      onKeyDown={(event) => {
        if (event.key === 'Enter') commit();
      }}
    />
  );
}
