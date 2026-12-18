import { type PanelModel } from '@grafana/data';

import { barGaugePanelMigrationHandler } from './BarGaugeMigrations';

describe('BarGauge Panel Migrations', () => {
  it('from 6.2', () => {
    const panel = {
      id: 7,
      links: [],
      options: {
        displayMode: 'lcd',
        fieldOptions: {
          calcs: ['mean'],
          defaults: {
            decimals: null,
            max: -22,
            min: 33,
            unit: 'watt',
          },
          mappings: [],
          override: {},
          thresholds: [
            {
              color: 'green',
              index: 0,
              value: -Infinity,
            },
            {
              color: 'orange',
              index: 1,
              value: 40,
            },
            {
              color: 'red',
              index: 2,
              value: 80,
            },
          ],
          values: false,
        },
        orientation: 'vertical',
      },
      pluginVersion: '6.2.0',
      targets: [],
      title: 'Usage',
      type: 'bargauge',
    } as Omit<PanelModel, 'fieldConfig'>;

    const newOptions = barGaugePanelMigrationHandler(panel as PanelModel);

    // should mutate panel model and move field config out of panel.options
    expect((panel as PanelModel).fieldConfig).toMatchInlineSnapshot(`
      {
        "defaults": {
          "color": {
            "mode": "thresholds",
          },
          "decimals": null,
          "mappings": [],
          "max": 33,
          "min": -22,
          "thresholds": {
            "mode": "absolute",
            "steps": [
              {
                "color": "green",
                "index": 0,
                "value": -Infinity,
              },
              {
                "color": "orange",
                "index": 1,
                "value": 40,
              },
              {
                "color": "red",
                "index": 2,
                "value": 80,
              },
            ],
          },
          "unit": "watt",
        },
        "overrides": [],
      }
    `);

    // should options options
    expect(newOptions).toMatchInlineSnapshot(`
      {
        "displayMode": "lcd",
        "orientation": "vertical",
        "reduceOptions": {
          "calcs": [
            "mean",
          ],
          "limit": undefined,
          "values": false,
        },
      }
    `);
  });
});

describe('BarGauge sortByValue migration', () => {
  const panelWith = (options: Record<string, unknown>) =>
    ({ id: 1, pluginVersion: '13.0.0', options, fieldConfig: { defaults: {}, overrides: [] } }) as unknown as PanelModel;

  it('maps sortByValue true to sortOrder desc and removes sortByValue', () => {
    const result = barGaugePanelMigrationHandler(panelWith({ sortByValue: true })) as Record<string, unknown>;
    expect(result.sortOrder).toBe('desc');
    expect(result).not.toHaveProperty('sortByValue');
  });

  it('maps sortByValue false to sortOrder none', () => {
    const result = barGaugePanelMigrationHandler(panelWith({ sortByValue: false })) as Record<string, unknown>;
    expect(result.sortOrder).toBe('none');
    expect(result).not.toHaveProperty('sortByValue');
  });

  it('maps a missing sortByValue to none without adding it back', () => {
    const result = barGaugePanelMigrationHandler(panelWith({ displayMode: 'basic' })) as Record<string, unknown>;
    expect(result).not.toHaveProperty('sortOrder');
    expect(result).not.toHaveProperty('sortByValue');
  });

  it('keeps an existing sortOrder and still removes sortByValue', () => {
    const result = barGaugePanelMigrationHandler(
      panelWith({ sortByValue: true, sortOrder: 'asc' })
    ) as Record<string, unknown>;
    expect(result.sortOrder).toBe('asc');
    expect(result).not.toHaveProperty('sortByValue');
  });

  it('keeps the shared single-stat migration output', () => {
    const result = barGaugePanelMigrationHandler(
      panelWith({ sortByValue: true, orientation: 'vertical', reduceOptions: { calcs: ['last'] } })
    ) as Record<string, unknown>;
    expect(result.reduceOptions).toEqual({ calcs: ['last'] });
    expect(result.orientation).toBe('vertical');
  });

  it('gives the same result when run twice', () => {
    const once = barGaugePanelMigrationHandler(panelWith({ sortByValue: true }));
    const twice = barGaugePanelMigrationHandler(
      panelWith(JSON.parse(JSON.stringify(once)) as Record<string, unknown>)
    );
    expect(twice).toEqual(once);
  });
});
