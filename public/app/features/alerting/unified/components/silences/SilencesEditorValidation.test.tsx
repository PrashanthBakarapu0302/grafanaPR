import { HttpResponse, http } from 'msw';
import { selectOptionInTest } from 'test/helpers/selectOptionInTest';
import { render, screen, type userEvent, waitFor } from 'test/test-utils';

import { contextSrv } from 'app/core/services/context_srv';
import { type SilenceCreatePayload } from 'app/plugins/datasource/alertmanager/types';

import { setupMswServer } from '../../mockApi';
import { grantUserPermissions, mockDataSource } from '../../mocks';
import { AlertmanagerProvider } from '../../state/AlertmanagerContext';
import { setupDataSources } from '../../testSetup/datasources';
import { DataSourceType, GRAFANA_RULES_SOURCE_NAME } from '../../utils/datasource';

import { SilencesEditor } from './SilencesEditor';
import { getDefaultSilenceFormValues } from './utils';

const server = setupMswServer();

const dataSources = {
  am: mockDataSource({ name: GRAFANA_RULES_SOURCE_NAME, type: DataSourceType.Alertmanager }),
};

const saveButton = () => screen.getByRole('button', { name: /save silence/i });
const durationField = () => screen.getByRole('textbox', { name: /^duration$/i });
const commentField = () => screen.getByLabelText(/comment/i);
const matcherLabelFields = () => screen.getAllByRole('textbox', { name: /^label$/i });
const matcherValueFields = () => screen.getAllByRole('textbox', { name: /^value$/i });
const operatorSelect = (index: number) => screen.getByRole('combobox', { name: 'operator' }) as HTMLElement;

const LONG_SILENCE_WARNING = 'This silence will last more than 30 days';
const DAY_MS = 24 * 60 * 60 * 1000;

/** A non-rule-scoped silence needs at least one complete matcher row before it can be saved. */
const fillFirstMatcher = async (user: ReturnType<typeof userEvent.setup>) => {
  await user.type(matcherLabelFields()[0], 'team');
  await user.type(matcherValueFields()[0], 'platform');
};

/** Captures each silence creation request body and answers with success. */
const captureCreateSilence = () => {
  const captured: { bodies: SilenceCreatePayload[] } = { bodies: [] };
  server.use(
    http.post('/api/alertmanager/:datasourceUid/api/v2/silences', async ({ request }) => {
      captured.bodies.push((await request.json()) as SilenceCreatePayload);
      return HttpResponse.json({ silenceId: '4bda5b38-7939-4887-9ec2-16323b8e3b4e' });
    })
  );
  return captured;
};

const renderEditor = () => {
  const onSilenceCreated = jest.fn();
  const { user } = render(
    <AlertmanagerProvider accessType="instance" alertmanagerSourceName={GRAFANA_RULES_SOURCE_NAME}>
      <SilencesEditor
        formValues={getDefaultSilenceFormValues()}
        alertManagerSourceName={GRAFANA_RULES_SOURCE_NAME}
        onSilenceCreated={onSilenceCreated}
        onCancel={jest.fn()}
      />
    </AlertmanagerProvider>
  );
  return { user, onSilenceCreated };
};

beforeEach(() => {
  setupDataSources(dataSources.am);
  grantUserPermissions([]);
  contextSrv.user.isSignedIn = true;
  contextSrv.user.name = 'admin';
});

describe('SilencesEditor duration presets', () => {
  it('sets the duration input and the end time when a preset is clicked', async () => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await user.click(screen.getByRole('radio', { name: '1d' }));

    expect(durationField()).toHaveValue('1d');
    await fillFirstMatcher(user);
    await user.click(saveButton());
    await waitFor(() => expect(onSilenceCreated).toHaveBeenCalledTimes(1));

    const { startsAt, endsAt } = captured.bodies[0];
    expect(new Date(endsAt).valueOf() - new Date(startsAt).valueOf()).toBe(DAY_MS);
  });

  it('marks the preset matching the typed duration as selected', async () => {
    const { user } = renderEditor();

    await user.clear(durationField());
    await user.type(durationField(), '6h');

    await waitFor(() => expect(screen.getByRole('radio', { name: '6h' })).toBeChecked());
    expect(screen.getByRole('radio', { name: '2h' })).not.toBeChecked();
  });
});

describe('SilencesEditor duration validation', () => {
  it.each(['abc', '0m', '2y'])('blocks submit for duration %p', async (value) => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await user.clear(durationField());
    await user.type(durationField(), value);
    await user.click(saveButton());

    await waitFor(() => expect(durationField()).toHaveAttribute('aria-invalid', 'true'));
    expect(captured.bodies).toHaveLength(0);
    expect(onSilenceCreated).not.toHaveBeenCalled();
  });
});

describe('SilencesEditor matcher validation', () => {
  it('blocks submit when a =~ matcher value is an invalid regex', async () => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await user.type(matcherLabelFields()[0], 'job');
    await user.type(matcherValueFields()[0], 'foo(');
    await selectOptionInTest(operatorSelect(0), '=~');
    await user.click(saveButton());

    expect(await screen.findByText('Invalid regular expression')).toBeInTheDocument();
    expect(captured.bodies).toHaveLength(0);
    expect(onSilenceCreated).not.toHaveBeenCalled();
  });

  it('accepts a valid =~ matcher value', async () => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await user.type(matcherLabelFields()[0], 'job');
    await user.type(matcherValueFields()[0], 'foo.*');
    await selectOptionInTest(operatorSelect(0), '=~');
    await user.click(saveButton());

    await waitFor(() => expect(onSilenceCreated).toHaveBeenCalledTimes(1));
    expect(captured.bodies[0].matchers).toEqual([{ isEqual: true, isRegex: true, name: 'job', value: 'foo.*' }]);
  });

  it('accepts the same invalid text with the = operator', async () => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await user.type(matcherLabelFields()[0], 'job');
    await user.type(matcherValueFields()[0], 'foo(');
    await user.click(saveButton());

    await waitFor(() => expect(onSilenceCreated).toHaveBeenCalledTimes(1));
    expect(captured.bodies[0].matchers).toEqual([{ isEqual: true, isRegex: false, name: 'job', value: 'foo(' }]);
  });

  it('shows "Duplicate matcher" on the later identical row and blocks submit', async () => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await user.type(matcherLabelFields()[0], 'severity');
    await user.type(matcherValueFields()[0], 'critical');
    await user.click(screen.getByRole('button', { name: /add matcher/i }));
    await user.type(matcherLabelFields()[1], 'severity');
    await user.type(matcherValueFields()[1], 'critical');
    await user.click(saveButton());

    expect(await screen.findByText('Duplicate matcher')).toBeInTheDocument();
    expect(captured.bodies).toHaveLength(0);
    expect(onSilenceCreated).not.toHaveBeenCalled();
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

  it('accepts a comment of three characters', async () => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await user.clear(commentField());
    await user.type(commentField(), 'abc');
    await fillFirstMatcher(user);
    await user.click(saveButton());

    await waitFor(() => expect(onSilenceCreated).toHaveBeenCalledTimes(1));
    expect(captured.bodies).toHaveLength(1);
  });
});

describe('SilencesEditor long-silence warning', () => {
  it('shows the warning for a 31-day silence and still submits', async () => {
    const captured = captureCreateSilence();
    const { user, onSilenceCreated } = renderEditor();

    await user.click(screen.getByRole('radio', { name: '7d' }));
    await user.clear(durationField());
    await user.type(durationField(), '31d');

    expect(await screen.findByText(LONG_SILENCE_WARNING)).toBeInTheDocument();

    await fillFirstMatcher(user);
    await user.click(saveButton());
    await waitFor(() => expect(onSilenceCreated).toHaveBeenCalledTimes(1));
    expect(captured.bodies).toHaveLength(1);
  });

  it('does not show the warning for a 2-hour silence', () => {
    renderEditor();

    expect(screen.queryByText(LONG_SILENCE_WARNING)).not.toBeInTheDocument();
  });
});
