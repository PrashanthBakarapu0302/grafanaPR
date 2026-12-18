import { t } from '@grafana/i18n';
import { type VizPanel } from '@grafana/scenes';

import { getDashboardSceneFor } from '../../utils/utils';
import { edit } from '../utils/edit';

export interface PanelMetadata {
  title: string;
  description?: string;
}

/**
 * Sets the title and description of a panel as one undoable edit.
 */
export function changePanelMetadata(panel: VizPanel, next: PanelMetadata) {
  const prev: PanelMetadata = {
    title: panel.state.title,
    description: panel.state.description,
  };

  if (prev.title === next.title && prev.description === next.description) {
    return;
  }

  const apply = (value: PanelMetadata) => {
    getDashboardSceneFor(panel).updatePanelTitle(panel, value.title);
    panel.setState({ description: value.description });
  };

  edit({
    meta: { actionId: 'panel.changeMetadata' },
    description: t('dashboard.edit-actions.panel-metadata', 'Edit panel title and description'),
    source: panel,
    perform: () => apply(next),
    undo: () => apply(prev),
  });
}
