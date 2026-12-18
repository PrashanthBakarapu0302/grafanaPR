import { map } from 'rxjs/operators';

import { getFieldDisplayName } from '../../field/fieldState';
import { type DataFrame, type Field, FieldType } from '../../types/dataFrame';
import { type DataTransformerInfo, TransformationApplicabilityLevels } from '../../types/transformations';

import { DataTransformerID } from './ids';

export type FillMissingValuesMode = 'value' | 'zero' | 'previous' | 'next';

export interface FillMissingValuesTransformerOptions {
  mode: FillMissingValuesMode;
  /** Used by mode 'value'. Defaults to 0. */
  value?: number | string;
  /** Field display names to fill. Empty or undefined means every non-time field. */
  fields?: string[];
}

const DEFAULT_VALUE = 0;

// Only null and undefined are gaps. NaN is a real (if odd) numeric value and is left alone.
function isMissing(v: unknown): boolean {
  return v === null || v === undefined;
}

function isTargetField(field: Field, frame: DataFrame, allFrames: DataFrame[], fields?: string[]): boolean {
  if (field.type === FieldType.time) {
    return false;
  }
  if (!fields || fields.length === 0) {
    return true;
  }
  return fields.includes(getFieldDisplayName(field, frame, allFrames));
}

function carryForward(values: unknown[]): unknown[] {
  const out = values.slice();
  let hasLast = false;
  let last: unknown;

  for (let i = 0; i < out.length; i++) {
    if (!isMissing(out[i])) {
      last = out[i];
      hasLast = true;
    } else if (hasLast) {
      out[i] = last;
    }
  }
  return out;
}

function carryBackward(values: unknown[]): unknown[] {
  const out = values.slice();
  let hasNext = false;
  let next: unknown;

  for (let i = out.length - 1; i >= 0; i--) {
    if (!isMissing(out[i])) {
      next = out[i];
      hasNext = true;
    } else if (hasNext) {
      out[i] = next;
    }
  }
  return out;
}

function fillWithConstant(values: unknown[], constant: unknown): unknown[] {
  return values.map((v) => (isMissing(v) ? constant : v));
}

function fillField(field: Field, mode: FillMissingValuesMode, value: number | string): Field {
  // 'zero' only applies to numeric fields; other types are left untouched.
  if (mode === 'zero' && field.type !== FieldType.number) {
    return field;
  }

  if (!field.values.some(isMissing)) {
    return field;
  }

  let values: unknown[];
  switch (mode) {
    case 'previous':
      values = carryForward(field.values);
      break;
    case 'next':
      values = carryBackward(field.values);
      break;
    case 'zero':
      values = fillWithConstant(field.values, 0);
      break;
    default:
      values = fillWithConstant(field.values, value);
      break;
  }

  return {
    ...field,
    values,
    state: {
      ...field.state,
      // Cached stats (min, max, mean, ...) no longer describe the filled values.
      calcs: undefined,
    },
  };
}

export function fillMissingValuesFrames(
  frames: DataFrame[],
  options: FillMissingValuesTransformerOptions
): DataFrame[] {
  const mode = options.mode ?? 'value';
  const value = options.value ?? DEFAULT_VALUE;

  return frames.map((frame) => {
    let changed = false;

    const fields = frame.fields.map((field) => {
      if (!isTargetField(field, frame, frames, options.fields)) {
        return field;
      }
      const next = fillField(field, mode, value);
      if (next !== field) {
        changed = true;
      }
      return next;
    });

    // Frames without a changed field are passed through as the same object.
    return changed ? { ...frame, fields } : frame;
  });
}

export const fillMissingValuesTransformer: DataTransformerInfo<FillMissingValuesTransformerOptions> = {
  id: DataTransformerID.fillMissingValues,
  name: 'Fill missing values',
  description: 'Replace null values with a constant, zero, or the previous or next known value.',
  defaultOptions: {
    mode: 'value',
    value: DEFAULT_VALUE,
  },

  isApplicable: (data: DataFrame[]) => {
    for (const frame of data) {
      for (const field of frame.fields) {
        if (field.values.some(isMissing)) {
          return TransformationApplicabilityLevels.Applicable;
        }
      }
    }
    return TransformationApplicabilityLevels.NotApplicable;
  },
  isApplicableDescription:
    'The Fill missing values transformation requires at least one null value in the data. No null values were found.',

  operator: (options) => (source) => source.pipe(map((data) => fillMissingValuesFrames(data, options))),
};
