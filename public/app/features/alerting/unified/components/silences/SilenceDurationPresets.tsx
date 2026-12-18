import { useFormContext } from 'react-hook-form';

import { addDurationToDate, dateTime, parseDuration } from '@grafana/data';
import { t } from '@grafana/i18n';
import { RadioButtonGroup } from '@grafana/ui';

import { type SilenceFormFields } from '../../types/silence-form';

export const DURATION_PRESETS = ['30m', '1h', '2h', '6h', '1d', '7d'];

/**
 * Quick duration choices for a silence. Selecting one sets the duration field and recomputes endsAt from startsAt,
 * the same as typing the duration.
 */
export const SilenceDurationPresets = () => {
  const { watch, setValue, getValues } = useFormContext<SilenceFormFields>();
  const duration = watch('duration');

  const options = DURATION_PRESETS.map((preset) => ({
    label: preset,
    value: preset,
  }));

  const onSelect = (preset: string) => {
    const startsAt = getValues('startsAt');
    setValue('duration', preset, { shouldDirty: true, shouldValidate: true });
    setValue('endsAt', dateTime(addDurationToDate(new Date(startsAt), parseDuration(preset))).toISOString(), {
      shouldDirty: true,
      shouldValidate: true,
    });
  };

  return (
    <RadioButtonGroup
      aria-label={t('alerting.silence-duration-presets.aria-label', 'Quick durations')}
      options={options}
      value={DURATION_PRESETS.includes(duration) ? duration : undefined}
      onChange={onSelect}
      size="sm"
    />
  );
};
