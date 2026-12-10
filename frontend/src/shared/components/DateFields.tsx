import { DatePickerInput, TimeInput } from '@mantine/dates';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

import { useDraft } from '@/shared/lib/useDraft';

type Props = {
  label: string;
  value: string;
  onChange: (value: string) => void;
  /** Whether the day can be taken off; an event always has one. */
  clearable?: boolean;
  /** What is wrong with the day, if anything. */
  error?: ReactNode;
};

/** A day, as YYYY-MM-DD. Choosing a day reports it. */
export function DateField({ label, value, onChange, clearable = true, error }: Props) {
  const { t, i18n } = useTranslation();
  return (
    <DatePickerInput
      label={label}
      // The field is a button that says what day it holds; the name tells which day it is for.
      aria-label={label}
      locale={i18n.language}
      valueFormat="D MMM YYYY"
      value={value || null}
      onChange={(next) => onChange(next ?? '')}
      error={error}
      clearable={clearable}
      clearButtonProps={{ 'aria-label': t('common.clear') }}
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
