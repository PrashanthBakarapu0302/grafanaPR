import { type PanelModel } from '@grafana/data';
import { sharedSingleStatMigrationHandler } from '@grafana/ui';

import { type Options } from './panelcfg.gen';

// Dashboards from the internal Grafana fork carry a boolean options.sortByValue that upstream never
// defined. It maps onto sortOrder, and sortByValue is removed so it does not linger in saved JSON.
// Panels that already have a sortOrder keep it. Running this twice gives the same result.
export const barGaugePanelMigrationHandler = (panel: PanelModel<Options>): Partial<Options> => {
  const shared: Partial<Options> & { sortByValue?: boolean } = sharedSingleStatMigrationHandler(panel);
  const { sortByValue, ...options } = shared;

  if (options.sortOrder === undefined) {
    options.sortOrder = sortByValue === true ? 'desc' : 'none';
  }

  return options;
};
