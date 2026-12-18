import { render } from '@testing-library/react';
import userEvent from '@testing-library/user-event';

import { VizPanel } from '@grafana/scenes';

import { changePanelMetadata } from '../actions/panel/changePanelMetadata';

import { DashboardScene } from './DashboardScene';
import { PanelMetadataModal } from './PanelMetadataModal';
import { DefaultGridLayoutManager } from './layout-default/DefaultGridLayoutManager';

function setup(opts: { title?: string; description?: string } = {}) {
  const panel = new VizPanel({
    key: 'panel-1',
    pluginId: 'table',
    title: opts.title ?? 'Original title',
    description: opts.description ?? 'Original description',
  });
  const modal = new PanelMetadataModal({ panelRef: panel.getRef() });
  const dashboard = new DashboardScene({
    isEditing: true,
    body: DefaultGridLayoutManager.fromVizPanels([panel]),
    overlay: modal,
  });
  const deactivate = dashboard.state.sidebar.activate();
  return { panel, modal, dashboard, deactivate };
}

describe('PanelMetadataModal', () => {
  let deactivate: (() => void) | undefined;
  afterEach(() => deactivate?.());

  it('Save applies title and description and records one undo entry', () => {
    const ctx = setup();
    deactivate = ctx.deactivate;

    ctx.modal.onSave('  New title  ', 'New description');

    expect(ctx.panel.state.title).toBe('New title');
    expect(ctx.panel.state.description).toBe('New description');
    expect(ctx.dashboard.state.sidebar.state.undoStack).toHaveLength(1);
  });

  it('undo restores both title and description in one step', () => {
    const ctx = setup();
    deactivate = ctx.deactivate;

    ctx.modal.onSave('New title', 'New description');
    ctx.dashboard.state.sidebar.state.undoStack[0].undo();

    expect(ctx.panel.state.title).toBe('Original title');
    expect(ctx.panel.state.description).toBe('Original description');
  });

  it('Cancel closes without changing the panel or adding an undo entry', () => {
    const ctx = setup();
    deactivate = ctx.deactivate;

    ctx.modal.onDismiss();

    expect(ctx.panel.state.title).toBe('Original title');
    expect(ctx.panel.state.description).toBe('Original description');
    expect(ctx.dashboard.state.sidebar.state.undoStack).toHaveLength(0);
  });

  it('Escape closes the modal through onDismiss without changing the panel', async () => {
    const ctx = setup();
    deactivate = ctx.deactivate;
    const dismiss = jest.spyOn(ctx.modal, 'onDismiss');

    render(<ctx.modal.Component model={ctx.modal} />);
    await userEvent.keyboard('{Escape}');

    expect(dismiss).toHaveBeenCalled();
    expect(ctx.panel.state.title).toBe('Original title');
    expect(ctx.dashboard.state.sidebar.state.undoStack).toHaveLength(0);
  });

  it('changePanelMetadata adds no undo entry when nothing changed', () => {
    const ctx = setup();
    deactivate = ctx.deactivate;

    changePanelMetadata(ctx.panel, {
      title: 'Original title',
      description: 'Original description',
    });

    expect(ctx.dashboard.state.sidebar.state.undoStack).toHaveLength(0);
  });
});
