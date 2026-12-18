import { type PanelModel } from '@grafana/data';
import { sharedSingleStatMigrationHandler } from '@grafana/ui';

import { type Options } from './panelcfg.gen';

// Dashboards from the internal Grafana fork carry a boolean options.sortByValue that upstream never
// defined. It maps onto sortOrder, and sortByValue is removed so it does not linger in saved JSON.
export const barGaugePanelMigrationHandler = (panel: PanelModel<Options>): Partial<Options> => {
  const options = sharedSingleStatMigrationHandler(panel) as Partial<Options> & { sortByValue?: unknown };

  if ('sortByValue' in options) {
    if (options.sortOrder === undefined) {
      options.sortOrder = options.sortByValue === true ? 'desc' : 'none';
    }
    delete options.sortByValue;
  }

  return options;
};
