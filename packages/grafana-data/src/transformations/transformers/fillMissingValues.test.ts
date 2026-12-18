import { toDataFrame } from '../../dataframe/processDataFrame';
import { type DataFrame, FieldType } from '../../types/dataFrame';
import { type DataTransformerConfig } from '../../types/transformations';
import { TransformationApplicabilityLevels } from '../../types/transformations';
import { mockTransformationsRegistry } from '../../utils/tests/mockTransformationsRegistry';
import { transformDataFrame } from '../transformDataFrame';

import {
  fillMissingValuesFrames,
  fillMissingValuesTransformer,
  type FillMissingValuesTransformerOptions,
} from './fillMissingValues';
import { DataTransformerID } from './ids';

function makeFrame(name: string, values: Array<number | null>, extra: { name?: string } = {}): DataFrame {
  return toDataFrame({
    name,
    fields: [
      {
        name: 'time',
        type: FieldType.time,
        values: values.map((_, i) => 1000 * (i + 1)),
      },
      { name: extra.name ?? 'value', type: FieldType.number, values },
    ],
  });
}

function valuesOf(frame: DataFrame, fieldName = 'value'): unknown[] {
  return frame.fields.find((f) => f.name === fieldName)!.values;
}

describe('fillMissingValues transformer', () => {
  beforeAll(() => {
    mockTransformationsRegistry([fillMissingValuesTransformer]);
  });

  describe('registration', () => {
    it('has the expected id', () => {
      expect(DataTransformerID.fillMissingValues).toBe('fillMissingValues');
      expect(fillMissingValuesTransformer.id).toBe(DataTransformerID.fillMissingValues);
    });

    it('defaults to value mode with 0', () => {
      expect(fillMissingValuesTransformer.defaultOptions).toEqual({
        mode: 'value',
        value: 0,
      });
    });
  });

  describe('mode value', () => {
    it('writes the configured value into null and undefined slots', () => {
      const frame = makeFrame('A', [1, null, 3, undefined as unknown as null]);
      const out = fillMissingValuesFrames([frame], { mode: 'value', value: 7 });
      expect(valuesOf(out[0])).toEqual([1, 7, 3, 7]);
    });

    it('defaults the value to 0 when none is set', () => {
      const frame = makeFrame('A', [null, 2]);
      const out = fillMissingValuesFrames([frame], { mode: 'value' });
      expect(valuesOf(out[0])).toEqual([0, 2]);
    });

    it('accepts a string value', () => {
      const frame = makeFrame('A', [null, 2]);
      const out = fillMissingValuesFrames([frame], {
        mode: 'value',
        value: 'n/a',
      });
      expect(valuesOf(out[0])).toEqual(['n/a', 2]);
    });

    it('leaves NaN alone', () => {
      const frame = makeFrame('A', [NaN, null]);
      const out = fillMissingValuesFrames([frame], { mode: 'value', value: 5 });
      const values = valuesOf(out[0]);
      expect(Number.isNaN(values[0])).toBe(true);
      expect(values[1]).toBe(5);
    });
  });

  describe('mode zero', () => {
    it('writes 0 into numeric fields', () => {
      const frame = makeFrame('A', [null, 4, null]);
      const out = fillMissingValuesFrames([frame], { mode: 'zero' });
      expect(valuesOf(out[0])).toEqual([0, 4, 0]);
    });

    it('leaves non-numeric fields untouched', () => {
      const frame = toDataFrame({
        name: 'S',
        fields: [
          { name: 'time', type: FieldType.time, values: [1000, 2000] },
          { name: 'label', type: FieldType.string, values: [null, 'x'] },
        ],
      });
      const out = fillMissingValuesFrames([frame], { mode: 'zero' });
      expect(valuesOf(out[0], 'label')).toEqual([null, 'x']);
      expect(out[0]).toBe(frame);
    });
  });

  describe('mode previous', () => {
    it('carries the last non-null value forward', () => {
      const frame = makeFrame('A', [1, null, null, 4, null]);
      const out = fillMissingValuesFrames([frame], { mode: 'previous' });
      expect(valuesOf(out[0])).toEqual([1, 1, 1, 4, 4]);
    });

    it('keeps leading nulls as null', () => {
      const frame = makeFrame('A', [null, null, 3, null]);
      const out = fillMissingValuesFrames([frame], { mode: 'previous' });
      expect(valuesOf(out[0])).toEqual([null, null, 3, 3]);
    });
  });

  describe('mode next', () => {
    it('carries the next non-null value backward', () => {
      const frame = makeFrame('A', [null, 2, null, null, 5]);
      const out = fillMissingValuesFrames([frame], { mode: 'next' });
      expect(valuesOf(out[0])).toEqual([2, 2, 5, 5, 5]);
    });

    it('keeps trailing nulls as null', () => {
      const frame = makeFrame('A', [1, null, 3, null, null]);
      const out = fillMissingValuesFrames([frame], { mode: 'next' });
      expect(valuesOf(out[0])).toEqual([1, 3, 3, null, null]);
    });
  });

  describe('frames and fields', () => {
    it('fills every frame in the input', () => {
      const a = makeFrame('A', [null, 1]);
      const b = makeFrame('B', [2, null]);
      const out = fillMissingValuesFrames([a, b], { mode: 'previous' });
      expect(valuesOf(out[0])).toEqual([null, 1]);
      expect(valuesOf(out[1])).toEqual([2, 2]);
    });

    it('never changes the time field', () => {
      const frame = toDataFrame({
        name: 'T',
        fields: [
          { name: 'time', type: FieldType.time, values: [null, 2000] },
          { name: 'value', type: FieldType.number, values: [null, 1] },
        ],
      });
      const out = fillMissingValuesFrames([frame], { mode: 'value', value: 9 });
      expect(out[0].fields[0].values).toEqual([null, 2000]);
      expect(out[0].fields[1].values).toEqual([9, 1]);
    });

    it('only touches the listed fields when a fields filter is set', () => {
      const frame = toDataFrame({
        name: 'M',
        fields: [
          { name: 'time', type: FieldType.time, values: [1000, 2000] },
          { name: 'a', type: FieldType.number, values: [null, 1] },
          { name: 'b', type: FieldType.number, values: [null, 2] },
        ],
      });
      const out = fillMissingValuesFrames([frame], {
        mode: 'value',
        value: 0,
        fields: ['b'],
      });
      expect(valuesOf(out[0], 'a')).toEqual([null, 1]);
      expect(valuesOf(out[0], 'b')).toEqual([0, 2]);
    });

    it('fills all non-time fields when fields is empty', () => {
      const frame = toDataFrame({
        name: 'M',
        fields: [
          { name: 'time', type: FieldType.time, values: [1000, 2000] },
          { name: 'a', type: FieldType.number, values: [null, 1] },
        ],
      });
      const out = fillMissingValuesFrames([frame], {
        mode: 'value',
        value: 0,
        fields: [],
      });
      expect(valuesOf(out[0], 'a')).toEqual([0, 1]);
    });
  });

  describe('immutability and metadata', () => {
    it('does not mutate the input frame or its fields', () => {
      const frame = makeFrame('A', [null, 1, null]);
      const snapshot = JSON.parse(JSON.stringify(frame.fields.map((f) => f.values)));
      const frozen = Object.freeze(frame.fields.map((f) => Object.freeze({ ...f, values: Object.freeze(f.values) })));
      const frozenFrame = { ...frame, fields: frozen as typeof frame.fields };

      const out = fillMissingValuesFrames([frozenFrame], { mode: 'previous' });

      expect(valuesOf(out[0])).toEqual([null, 1, 1]);
      expect(frame.fields.map((f) => f.values)).toEqual(snapshot);
      expect(out[0]).not.toBe(frozenFrame);
    });

    it('returns the same frame object when nothing needs filling', () => {
      const frame = makeFrame('A', [1, 2]);
      const out = fillMissingValuesFrames([frame], { mode: 'value', value: 0 });
      expect(out[0]).toBe(frame);
    });

    it('clears cached calcs on changed fields only', () => {
      const frame = toDataFrame({
        name: 'C',
        fields: [
          { name: 'time', type: FieldType.time, values: [1000, 2000] },
          {
            name: 'a',
            type: FieldType.number,
            values: [null, 1],
            state: { calcs: { mean: 1 } },
          },
          {
            name: 'b',
            type: FieldType.number,
            values: [1, 2],
            state: { calcs: { mean: 1.5 } },
          },
        ],
      });
      const out = fillMissingValuesFrames([frame], { mode: 'value', value: 0 });
      expect(out[0].fields[1].state?.calcs).toBeUndefined();
      expect(out[0].fields[2]).toBe(frame.fields[2]);
    });

    it('keeps nanos untouched', () => {
      const frame = toDataFrame({
        name: 'N',
        fields: [
          { name: 'time', type: FieldType.time, values: [1000, 2000] },
          { name: 'value', type: FieldType.number, values: [null, 1] },
        ],
      });
      frame.fields[1].nanos = [11, 22];
      const out = fillMissingValuesFrames([frame], { mode: 'value', value: 0 });
      expect(out[0].fields[1].nanos).toEqual([11, 22]);
    });
  });

  describe('through the transformer pipeline', () => {
    it('applies options via transformDataFrame', async () => {
      const frame = makeFrame('A', [null, 2, null]);
      const cfg: DataTransformerConfig<FillMissingValuesTransformerOptions> = {
        id: DataTransformerID.fillMissingValues,
        options: { mode: 'next' },
      };

      await expect(transformDataFrame([cfg], [frame])).toEmitValuesWith((received) => {
        expect(valuesOf(received[0][0])).toEqual([2, 2, null]);
      });
    });
  });

  describe('isApplicable', () => {
    it('is applicable when a field has a null value', () => {
      expect(fillMissingValuesTransformer.isApplicable!([makeFrame('A', [1, null])])).toBe(
        TransformationApplicabilityLevels.Applicable
      );
    });

    it('is applicable when a field has an undefined value', () => {
      const frame = makeFrame('A', [1, undefined as unknown as null]);
      expect(fillMissingValuesTransformer.isApplicable!([frame])).toBe(TransformationApplicabilityLevels.Applicable);
    });

    it('is not applicable when no value is missing', () => {
      expect(fillMissingValuesTransformer.isApplicable!([makeFrame('A', [1, 2])])).toBe(
        TransformationApplicabilityLevels.NotApplicable
      );
    });

    it('does not treat NaN as missing', () => {
      expect(fillMissingValuesTransformer.isApplicable!([makeFrame('A', [NaN, 2])])).toBe(
        TransformationApplicabilityLevels.NotApplicable
      );
    });
  });
});
