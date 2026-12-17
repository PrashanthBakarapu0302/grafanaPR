import { useFormContext, useWatch } from 'react-hook-form';

import { addDurationToDate, dateTime, isValidDate, parseDuration } from '@grafana/data';
import { t } from '@grafana/i18n';
import { RadioButtonGroup } from '@grafana/ui';

import { type SilenceFormFields } from '../../types/silence-form';

import { durationToMilliseconds } from './silenceValidation';

const DURATION_PRESETS = ['30m', '1h', '2h', '6h', '1d', '7d'];

const PRESET_OPTIONS = DURATION_PRESETS.map((preset) => ({ label: preset, value: preset }));

/**
 * Quick duration choices shown above the Duration field.
 * Selecting one sets the duration and recomputes endsAt from startsAt, the same as typing it.
 */
export const SilenceDurationPresets = () => {
  const { getValues, setValue, control } = useFormContext<SilenceFormFields>();
  const duration = useWatch({ control, name: 'duration' });

  const currentMs = durationToMilliseconds(duration ?? '');
  const selected = DURATION_PRESETS.find((preset) => durationToMilliseconds(preset) === currentMs);

  const onChange = (preset: string) => {
    const { startsAt } = getValues();
    setValue('duration', preset, { shouldDirty: true, shouldValidate: true });

    if (isValidDate(startsAt)) {
      const endsAt = addDurationToDate(new Date(startsAt), parseDuration(preset));
      setValue('endsAt', dateTime(endsAt).toISOString(), { shouldDirty: true });
    }
  };

  return (
    <RadioButtonGroup
      aria-label={t('alerting.silence-duration-presets.aria-label', 'Silence duration presets')}
      options={PRESET_OPTIONS}
      value={selected}
      onChange={onChange}
      size="sm"
    />
  );
};
