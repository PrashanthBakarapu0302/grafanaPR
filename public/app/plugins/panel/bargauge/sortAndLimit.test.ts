import { type FieldDisplay } from '@grafana/data';

import { getSeriesForDisplayedValues, sortAndLimitFieldDisplays } from './BarGaugePanel';

// Builds a FieldDisplay carrying only what sorting reads (display.numeric) plus a name for assertions.
function item(name: string, numeric: number): FieldDisplay {
  return {
    name,
    field: {},
    display: { text: String(numeric), numeric },
    hasLinks: false,
  } as FieldDisplay;
}

function names(values: FieldDisplay[]): string[] {
  return values.map((v) => v.name);
}

describe('sortAndLimitFieldDisplays', () => {
  // NaN and a tie (b and e are both 5) are included on purpose.
  const values = () => [item('a', 3), item('b', 5), item('c', NaN), item('d', 1), item('e', 5)];

  it('keeps query order when sortOrder is none', () => {
    expect(names(sortAndLimitFieldDisplays(values(), 'none', 0))).toEqual(['a', 'b', 'c', 'd', 'e']);
  });

  it('sorts ascending with NaN last and ties in query order', () => {
    expect(names(sortAndLimitFieldDisplays(values(), 'asc', 0))).toEqual(['d', 'a', 'b', 'e', 'c']);
  });

  it('sorts descending with NaN still last and ties in query order', () => {
    expect(names(sortAndLimitFieldDisplays(values(), 'desc', 0))).toEqual(['b', 'e', 'a', 'd', 'c']);
  });

  it('puts non-numeric values last in both directions', () => {
    const textual = { ...item('text', 0), display: { text: 'n/a', numeric: undefined } as unknown as FieldDisplay['display'] };
    const withText = [textual, item('x', 2)];

    expect(names(sortAndLimitFieldDisplays(withText, 'asc', 0))).toEqual(['x', 'text']);
    expect(names(sortAndLimitFieldDisplays(withText, 'desc', 0))).toEqual(['x', 'text']);
  });

  it('does not mutate the input array', () => {
    const input = values();
    sortAndLimitFieldDisplays(input, 'desc', 0);
    expect(names(input)).toEqual(['a', 'b', 'c', 'd', 'e']);
  });

  it('takes the top N after sorting descending', () => {
    expect(names(sortAndLimitFieldDisplays(values(), 'desc', 2))).toEqual(['b', 'e']);
  });

  it('takes the first N in query order when not sorted', () => {
    expect(names(sortAndLimitFieldDisplays(values(), 'none', 2))).toEqual(['a', 'b']);
  });

  it.each([0, -1])('shows all bars when maxBars is %s', (maxBars) => {
    expect(names(sortAndLimitFieldDisplays(values(), 'asc', maxBars))).toHaveLength(5);
  });
});

describe('getSeriesForDisplayedValues', () => {
  it('keeps only the fields whose bars are displayed', () => {
    const frameA = {
      name: 'a',
      length: 1,
      fields: [
        { name: 'cpu', type: 'number', config: {}, values: [1] },
        { name: 'mem', type: 'number', config: {}, values: [2] },
      ],
    };
    const frameB = {
      name: 'b',
      length: 1,
      fields: [{ name: 'disk', type: 'number', config: {}, values: [3] }],
    };

    const displayed = [
      { ...item('cpu', 1), view: { dataFrame: frameA }, colIndex: 0 },
      { ...item('disk', 3), view: { dataFrame: frameB }, colIndex: 0 },
    ] as unknown as FieldDisplay[];

    const series = getSeriesForDisplayedValues([frameA, frameB] as never, displayed);

    expect(series.map((f) => f.fields.map((field) => field.name))).toEqual([['cpu'], ['disk']]);
  });
});
