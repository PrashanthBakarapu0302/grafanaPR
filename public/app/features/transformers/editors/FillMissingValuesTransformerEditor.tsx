import { useMemo } from 'react';

import { type DataFrame, type SelectableValue, type TransformerUIProps, getFieldDisplayName } from '@grafana/data';
import { type FillMissingValuesMode, type FillMissingValuesTransformerOptions } from '@grafana/data/internal';
import { t } from '@grafana/i18n';
import { InlineField, InlineFieldRow, Input, MultiSelect, Select } from '@grafana/ui';

/** Every distinct field display name across the input frames, in first-seen order. */
function getFieldNames(input: DataFrame[]): string[] {
  const names = new Set<string>();
  for (const frame of input) {
    for (const field of frame.fields) {
      names.add(getFieldDisplayName(field, frame, input));
    }
  }
  return Array.from(names);
}

export const FillMissingValuesTransformerEditor = ({
  input,
  options,
  onChange,
}: TransformerUIProps<FillMissingValuesTransformerOptions>) => {
  const fieldNames = useMemo(() => getFieldNames(input), [input]);

  const modeOptions: Array<SelectableValue<FillMissingValuesMode>> = [
    {
      value: 'value',
      label: t('transformers.fill-missing-values-transformer-editor.mode-value', 'Value'),
      description: t(
        'transformers.fill-missing-values-transformer-editor.mode-value-description',
        'Replace missing values with the value below.'
      ),
    },
    {
      value: 'zero',
      label: t('transformers.fill-missing-values-transformer-editor.mode-zero', 'Zero'),
      description: t(
        'transformers.fill-missing-values-transformer-editor.mode-zero-description',
        'Replace missing values with 0 in numeric fields.'
      ),
    },
    {
      value: 'previous',
      label: t('transformers.fill-missing-values-transformer-editor.mode-previous', 'Previous'),
      description: t(
        'transformers.fill-missing-values-transformer-editor.mode-previous-description',
        'Carry the last known value forward.'
      ),
    },
    {
      value: 'next',
      label: t('transformers.fill-missing-values-transformer-editor.mode-next', 'Next'),
      description: t(
        'transformers.fill-missing-values-transformer-editor.mode-next-description',
        'Carry the next known value backward.'
      ),
    },
  ];

  const fieldOptions: Array<SelectableValue<string>> = fieldNames.map((name) => ({ label: name, value: name }));
  const selectedFields: Array<SelectableValue<string>> = (options.fields ?? []).map((name) => ({
    label: name,
    value: name,
  }));

  return (
    <>
      <InlineFieldRow>
        <InlineField label={t('transformers.fill-missing-values-transformer-editor.label-mode', 'Mode')} grow>
          <Select<FillMissingValuesMode>
            aria-label={t('transformers.fill-missing-values-transformer-editor.label-mode', 'Mode')}
            options={modeOptions}
            value={options.mode ?? 'value'}
            onChange={(v) => onChange({ ...options, mode: v.value ?? 'value' })}
          />
        </InlineField>
      </InlineFieldRow>
      {options.mode === 'value' && (
        <InlineFieldRow>
          <InlineField label={t('transformers.fill-missing-values-transformer-editor.label-value', 'Value')} grow>
            <Input
              aria-label={t('transformers.fill-missing-values-transformer-editor.label-value', 'Value')}
              type="text"
              value={options.value ?? ''}
              placeholder={t('transformers.fill-missing-values-transformer-editor.placeholder-value', '0')}
              onChange={(e) => onChange({ ...options, value: e.currentTarget.value })}
            />
          </InlineField>
        </InlineFieldRow>
      )}
      <InlineFieldRow>
        <InlineField
          label={t('transformers.fill-missing-values-transformer-editor.label-fields', 'Fields')}
          tooltip={t(
            'transformers.fill-missing-values-transformer-editor.tooltip-fields',
            'Leave empty to fill all non-time fields.'
          )}
          grow
        >
          <MultiSelect<string>
            aria-label={t('transformers.fill-missing-values-transformer-editor.label-fields', 'Fields')}
            options={fieldOptions}
            value={selectedFields}
            placeholder={t('transformers.fill-missing-values-transformer-editor.placeholder-fields', 'All fields')}
            onChange={(values) => onChange({ ...options, fields: values.map((v) => v.value!) })}
          />
        </InlineField>
      </InlineFieldRow>
    </>
  );
};
