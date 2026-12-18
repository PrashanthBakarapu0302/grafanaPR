import {
  createDataFrame,
  FieldType,
  getPanelDataSummary,
  PanelOptionsEditorBuilder,
  standardEditorsRegistry,
  VizOrientation,
} from '@grafana/data';
import { BarGaugeDisplayMode, BarGaugeSizing, BigValueTextMode } from '@grafana/schema';
import { getAllOptionEditors } from 'app/core/components/OptionsUI/registry';

import { plugin } from './module';
import { type Options } from './panelcfg.gen';

standardEditorsRegistry.setInit(getAllOptionEditors);

function buildItems() {
  const builder = new PanelOptionsEditorBuilder<Options>();
  plugin.getPanelOptionsSupplier()(builder, { data: [] });
  return builder.getItems();
}

describe('bargauge module', () => {
  it('wires up all shared handlers on the plugin', () => {
    expect(plugin.onPanelTypeChanged).toBeDefined();
    expect(plugin.onPanelMigration).toBeDefined();
    expect(plugin.fieldConfigRegistry).toBeDefined();

    // Exercise the public suggestions/presets API rather than reaching into the
    // private suppliers to prove they are wired up.
    const dataSummary = getPanelDataSummary([
      createDataFrame({
        fields: [
          { name: 'time', type: FieldType.time, values: [1, 2, 3] },
          { name: 'value', type: FieldType.number, values: [10, 20, 30] },
        ],
      }),
    ]);

    expect(plugin.getSuggestions(dataSummary)?.length).toBeGreaterThan(0);
    expect(plugin.getPresets({ dataSummary })?.length).toBeGreaterThan(0);
  });

  it('registers the expected bar gauge options', () => {
    const paths = buildItems().map((item) => item.path);
    expect(paths).toMatchSnapshot();
  });

  it('uses defaults from panelcfg for the display mode option', () => {
    const displayMode = buildItems().find((item) => item.path === 'displayMode');
    expect(displayMode?.defaultValue).toBe(BarGaugeDisplayMode.Gradient);
  });

  it('registers textMode as an always-visible dropdown defaulting to Auto', () => {
    const textMode = buildItems().find((item) => item.path === 'textMode');

    expect(textMode?.defaultValue).toBe(BigValueTextMode.Auto);
    expect(textMode?.showIf).toBeUndefined();
  });

  it('registers two namePlacement radios gated by orientation', () => {
    const items = buildItems().filter((item) => item.path === 'namePlacement');
    expect(items).toHaveLength(2);

    const nonVertical = { orientation: VizOrientation.Horizontal } as Options;
    const vertical = { orientation: VizOrientation.Vertical } as Options;

    // Exactly one of the two radios should show for a given orientation.
    expect(items.filter((item) => item.showIf?.(nonVertical, undefined))).toHaveLength(1);
    expect(items.filter((item) => item.showIf?.(vertical, undefined))).toHaveLength(1);
  });

  it('defaults sort order to none and max bars to 0 (show all)', () => {
    const items = buildItems();
    expect(items.find((item) => item.path === 'sortOrder')?.defaultValue).toBe('none');
    expect(items.find((item) => item.path === 'maxBars')?.defaultValue).toBe(0);
  });

  it('offers None, Ascending and Descending as sort order radio values', () => {
    const sortOrder = buildItems().find((item) => item.path === 'sortOrder');
    const values = (sortOrder?.settings?.options ?? []).map((option: { value: string }) => option.value);
    expect(values).toEqual(['none', 'asc', 'desc']);
    expect(sortOrder?.showIf).toBeUndefined();
  });

  it('gives max bars a 0-100 slider in steps of 1 and is always shown', () => {
    const maxBars = buildItems().find((item) => item.path === 'maxBars');
    expect(maxBars?.settings).toEqual({ min: 0, max: 100, step: 1 });
    expect(maxBars?.description).toBe('0 shows all bars');
    expect(maxBars?.showIf).toBeUndefined();
  });

  it('places sort order and max bars after text mode', () => {
    const paths = buildItems().map((item) => item.path);
    const textMode = paths.indexOf('textMode');
    expect(paths.indexOf('sortOrder')).toBe(textMode + 1);
    expect(paths.indexOf('maxBars')).toBe(textMode + 2);
  });

  it('hides "show unfilled" for the LCD display mode', () => {
    const showUnfilled = buildItems().find((item) => item.path === 'showUnfilled');
    expect(showUnfilled?.showIf?.({ displayMode: BarGaugeDisplayMode.Lcd } as Options, undefined)).toBe(false);
    expect(showUnfilled?.showIf?.({ displayMode: BarGaugeDisplayMode.Basic } as Options, undefined)).toBe(true);
  });

  it('only shows manual size sliders when sizing is manual', () => {
    const items = buildItems();
    const minVizWidth = items.find((item) => item.path === 'minVizWidth');
    const minVizHeight = items.find((item) => item.path === 'minVizHeight');
    const maxVizHeight = items.find((item) => item.path === 'maxVizHeight');

    const autoVertical = { sizing: BarGaugeSizing.Auto, orientation: VizOrientation.Vertical } as Options;
    const manualVertical = { sizing: BarGaugeSizing.Manual, orientation: VizOrientation.Vertical } as Options;
    const manualHorizontal = { sizing: BarGaugeSizing.Manual, orientation: VizOrientation.Horizontal } as Options;

    expect(minVizWidth?.showIf?.(autoVertical, undefined)).toBe(false);
    expect(minVizWidth?.showIf?.(manualVertical, undefined)).toBe(true);
    // width slider is for vertical orientation only
    expect(minVizWidth?.showIf?.(manualHorizontal, undefined)).toBe(false);

    // height sliders are for horizontal orientation only
    expect(minVizHeight?.showIf?.(manualHorizontal, undefined)).toBe(true);
    expect(maxVizHeight?.showIf?.(manualHorizontal, undefined)).toBe(true);
    expect(minVizHeight?.showIf?.(manualVertical, undefined)).toBe(false);
  });
});
