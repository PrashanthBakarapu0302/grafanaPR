import { HttpResponse, http } from 'msw';
import { render, screen, waitFor } from 'test/test-utils';

import { addDurationToDate, dateTime, parseDuration } from '@grafana/data';
import { contextSrv } from 'app/core/services/context_srv';
import { type SilenceCreatePayload } from 'app/plugins/datasource/alertmanager/types';

import { setupMswServer } from '../../mockApi';
import { grantUserPermissions, mockDataSource } from '../../mocks';
import { AlertmanagerProvider } from '../../state/AlertmanagerContext';
import { setupDataSources } from '../../testSetup/datasources';
import { DataSourceType, GRAFANA_RULES_SOURCE_NAME } from '../../utils/datasource';

import { SilencesEditor } from './SilencesEditor';

const server = setupMswServer();

const dataSources = {
  am: mockDataSource({
    name: GRAFANA_RULES_SOURCE_NAME,
    type: DataSourceType.Alertmanager,
  }),
};

const saveButton = () => screen.getByRole('button', { name: /save silence/i });
const durationInput = () => screen.getByLabelText(/^duration$/i);
const commentField = () => screen.getByLabelText(/comment/i);

/** Fills the default empty matcher row: a silence without a rule scope requires its matchers. */
const fillDefaultMatcher = async (user: ReturnType<typeof renderEditor>['user']) => {
  await user.type(screen.getByRole('textbox', { name: /^label$/i }), 'team');
  await user.type(screen.getByRole('textbox', { name: /^value$/i }), 'core');
};

const renderEditor = () => {
  const onSilenceCreated = jest.fn();
  const { user } = render(
    <AlertmanagerProvider accessType="instance" alertmanagerSourceName={GRAFANA_RULES_SOURCE_NAME}>
      <SilencesEditor
        alertManagerSourceName={GRAFANA_RULES_SOURCE_NAME}
        onSilenceCreated={onSilenceCreated}
        onCancel={jest.fn()}
      />
    </AlertmanagerProvider>
  );
  return { user, onSilenceCreated };
};

const captureCreateSilence = () => {
  const captured: { bodies: SilenceCreatePayload[] } = { bodies: [] };
  server.use(
    http.post('/api/alertmanager/:datasourceUid/api/v2/silences', async ({ request }) => {
      captured.bodies.push((await request.json()) as SilenceCreatePayload);
      return HttpResponse.json({
        silenceId: '4bda5b38-7939-4887-9ec2-16323b8e3b4e',
      });
    })
  );
  return captured;
};

/** Minutes between two ISO timestamps, rounded, to compare the silence length. */
const minutesBetween = (startIso: string, endIso: string) =>
  Math.round((new Date(endIso).getTime() - new Date(startIso).getTime()) / 60000);

beforeEach(() => {
  setupDataSources(dataSources.am);
  grantUserPermissions([]);
  contextSrv.user.isSignedIn = true;
  contextSrv.user.name = 'admin';
});

describe('SilencesEditor duration presets', () => {
  it('sets the duration and recomputes endsAt when a preset is clicked', async () => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await user.click(screen.getByRole('radio', { name: '6h' }));

    expect(durationInput()).toHaveValue('6h');
    await fillDefaultMatcher(user);
    await user.type(commentField(), 'maintenance window');
    await user.click(saveButton());

    await waitFor(() => expect(onSilenceCreated).toHaveBeenCalledTimes(1));
    expect(minutesBetween(captured.bodies[0].startsAt, captured.bodies[0].endsAt)).toBe(360);
  });

  it('marks the preset that matches a typed duration as selected', async () => {
    const { user } = renderEditor();

    await user.click(screen.getByRole('radio', { name: '1d' }));
    expect(screen.getByRole('radio', { name: '1d' })).toBeChecked();

    await user.clear(durationInput());
    await user.type(durationInput(), '2h');

    await waitFor(() => expect(screen.getByRole('radio', { name: '2h' })).toBeChecked());
    expect(screen.getByRole('radio', { name: '1d' })).not.toBeChecked();
  });

  it('selects no preset for a duration that is not one of them', async () => {
    const { user } = renderEditor();

    await user.clear(durationInput());
    await user.type(durationInput(), '45m');

    for (const preset of ['30m', '1h', '2h', '6h', '1d', '7d']) {
      expect(screen.getByRole('radio', { name: preset })).not.toBeChecked();
    }
  });
});

describe('SilencesEditor duration validation', () => {
  it.each(['abc', '0m', '2y'])('blocks submit for the invalid duration %p', async (value) => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await user.clear(durationInput());
    await user.type(durationInput(), value);
    await user.click(saveButton());

    expect(await screen.findByText(/invalid duration|at most 1 year|at least 1 minute/i)).toBeInTheDocument();
    expect(captured.bodies).toHaveLength(0);
    expect(onSilenceCreated).not.toHaveBeenCalled();
  });
});

describe('SilencesEditor matcher validation', () => {
  it('shows an error on the row with an invalid regex and blocks submit', async () => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await user.type(screen.getByRole('textbox', { name: /^label$/i }), 'job');
    await user.click(screen.getByRole('combobox', { name: /operator/i }));
    await user.click(await screen.findByText('=~', { selector: '[role="option"] *' }));
    await user.type(screen.getByRole('textbox', { name: /^value$/i }), 'foo(');
    await user.click(saveButton());

    expect(await screen.findByText('Invalid regular expression')).toBeInTheDocument();
    expect(captured.bodies).toHaveLength(0);
    expect(onSilenceCreated).not.toHaveBeenCalled();
  });

  it('accepts a valid regex with =~', async () => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await user.type(screen.getByRole('textbox', { name: /^label$/i }), 'job');
    await user.click(screen.getByRole('combobox', { name: /operator/i }));
    await user.click(await screen.findByText('=~', { selector: '[role="option"] *' }));
    await user.type(screen.getByRole('textbox', { name: /^value$/i }), 'foo.*');
    await user.click(saveButton());

    await waitFor(() => expect(onSilenceCreated).toHaveBeenCalledTimes(1));
    expect(captured.bodies[0].matchers).toContainEqual({
      isEqual: true,
      isRegex: true,
      name: 'job',
      value: 'foo.*',
    });
  });

  it('accepts the same invalid text when the operator is equality', async () => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await user.type(screen.getByRole('textbox', { name: /^label$/i }), 'job');
    await user.type(screen.getByRole('textbox', { name: /^value$/i }), 'foo(');
    await user.click(saveButton());

    await waitFor(() => expect(onSilenceCreated).toHaveBeenCalledTimes(1));
    expect(captured.bodies[0].matchers).toContainEqual({
      isEqual: true,
      isRegex: false,
      name: 'job',
      value: 'foo(',
    });
  });

  it('flags a duplicate matcher and blocks submit', async () => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await user.click(screen.getByRole('button', { name: /add matcher/i }));
    const labels = screen.getAllByRole('textbox', { name: /^label$/i });
    const values = screen.getAllByRole('textbox', { name: /^value$/i });
    await user.type(labels[0], 'severity');
    await user.type(values[0], 'warning');
    await user.type(labels[1], 'severity');
    await user.type(values[1], 'warning');
    await user.click(saveButton());

    expect(await screen.findByText('Duplicate matcher')).toBeInTheDocument();
    expect(captured.bodies).toHaveLength(0);
    expect(onSilenceCreated).not.toHaveBeenCalled();
  });

  it('does not flag empty matcher rows as duplicates', async () => {
    const { user } = renderEditor();

    await user.click(screen.getByRole('button', { name: /add matcher/i }));
    await user.click(screen.getByRole('button', { name: /add matcher/i }));
    await user.click(saveButton());

    expect(await screen.findAllByText('Required.')).not.toHaveLength(0);
    expect(screen.queryByText('Duplicate matcher')).not.toBeInTheDocument();
  });
});

describe('SilencesEditor comment validation', () => {
  it.each(['ab', '   '])('blocks submit for the comment %p', async (value) => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await user.clear(commentField());
    await user.type(commentField(), value);
    await user.click(saveButton());

    expect(await screen.findByText('Comment must be at least 3 characters')).toBeInTheDocument();
    expect(captured.bodies).toHaveLength(0);
    expect(onSilenceCreated).not.toHaveBeenCalled();
  });

  it('accepts a comment of 3 characters', async () => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await fillDefaultMatcher(user);
    await user.clear(commentField());
    await user.type(commentField(), 'abc');
    await user.click(saveButton());

    await waitFor(() => expect(onSilenceCreated).toHaveBeenCalledTimes(1));
    expect(captured.bodies[0].comment).toBe('abc');
  });
});

describe('SilencesEditor long-silence warning', () => {
  it('shows a non-blocking warning for a silence longer than 30 days and still submits', async () => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await fillDefaultMatcher(user);
    await user.clear(durationInput());
    await user.type(durationInput(), '31d');

    expect(await screen.findByText('This silence will last more than 30 days')).toBeInTheDocument();

    await user.click(saveButton());
    await waitFor(() => expect(onSilenceCreated).toHaveBeenCalledTimes(1));
    expect(captured.bodies).toHaveLength(1);
  });

  it('does not show the warning for a 2 hour silence', async () => {
    const { user } = renderEditor();

    await user.clear(durationInput());
    await user.type(durationInput(), '2h');

    expect(screen.queryByText('This silence will last more than 30 days')).not.toBeInTheDocument();
  });
});

// Guards the endsAt arithmetic used by the presets against the same helpers the editor uses.
describe('preset end time', () => {
  it('equals startsAt plus the preset duration', () => {
    const start = dateTime('2026-01-01T00:00:00Z').toDate();
    const end = addDurationToDate(start, parseDuration('1d'));
    expect(end.toISOString()).toBe('2026-01-02T00:00:00.000Z');
  });
});
