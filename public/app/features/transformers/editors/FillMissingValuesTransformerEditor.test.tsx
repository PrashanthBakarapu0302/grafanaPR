import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';

import { type DataFrame, FieldType, toDataFrame } from '@grafana/data';
import { type FillMissingValuesTransformerOptions } from '@grafana/data/internal';

import { FillMissingValuesTransformerEditor } from './FillMissingValuesTransformerEditor';

const input: DataFrame[] = [
  toDataFrame({
    fields: [
      { name: 'time', type: FieldType.time, values: [1000] },
      { name: 'cpu', type: FieldType.number, values: [null] },
      { name: 'mem', type: FieldType.number, values: [1] },
    ],
  }),
];

function renderEditor(options: FillMissingValuesTransformerOptions, onChange = jest.fn()) {
  render(<FillMissingValuesTransformerEditor input={input} options={options} onChange={onChange} />);
  return onChange;
}

describe('FillMissingValuesTransformerEditor', () => {
  it('shows the value input only when mode is value', () => {
    renderEditor({ mode: 'value', value: 0 });
    expect(screen.getByRole('textbox', { name: 'Value' })).toBeInTheDocument();
  });

  it.each(['zero', 'previous', 'next'] as const)('hides the value input when mode is %s', (mode) => {
    renderEditor({ mode });
    expect(screen.queryByRole('textbox', { name: 'Value' })).not.toBeInTheDocument();
  });

  it('calls onChange with the merged options when the value changes', async () => {
    const onChange = renderEditor({ mode: 'value', value: 0, fields: ['cpu'] });

    await userEvent.type(screen.getByRole('textbox', { name: 'Value' }), '5');

    expect(onChange).toHaveBeenLastCalledWith(expect.objectContaining({ mode: 'value', value: '05', fields: ['cpu'] }));
  });

  it('calls onChange with the merged options when the mode changes', async () => {
    const onChange = renderEditor({ mode: 'value', value: 3, fields: ['cpu'] });

    await userEvent.click(screen.getByRole('combobox', { name: 'Mode' }));
    await userEvent.click(await screen.findByText('Previous'));

    expect(onChange).toHaveBeenLastCalledWith({
      mode: 'previous',
      value: 3,
      fields: ['cpu'],
    });
  });

  it('offers the input field names and calls onChange with the selected fields', async () => {
    const onChange = renderEditor({ mode: 'zero' });

    await userEvent.click(screen.getByRole('combobox', { name: 'Fields' }));
    await userEvent.click(await screen.findByText('cpu'));

    expect(onChange).toHaveBeenLastCalledWith({
      mode: 'zero',
      fields: ['cpu'],
    });
  });
});
