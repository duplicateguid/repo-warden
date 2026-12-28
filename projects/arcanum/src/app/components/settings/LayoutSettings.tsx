import { PanelLeft, RectangleHorizontal, Rows3 } from 'lucide-react';
import { Switch } from '@loom/ui/switch';
import { TILE_PANEL_CLASS } from '../settingsPanelClasses';
import { searchable } from '../settingsSearch';
import { Surface } from '../../skins/primitives/Surface';
import { useAppearance } from '../../context/AppearanceContext';
import type { SidebarIconSize, WorkspaceWidth } from '../../lib/fonts';
import { SegmentedControl } from './SegmentedControl';

const SIDEBAR_ICON_OPTIONS: { value: SidebarIconSize; label: string }[] = [
  { value: 'small', label: 'Small' },
  { value: 'medium', label: 'Medium' },
  { value: 'large', label: 'Large' },
];

const WORKSPACE_WIDTH_OPTIONS: { value: WorkspaceWidth; label: string }[] = [
  { value: 'compact', label: 'Compact' },
  { value: 'comfortable', label: 'Comfortable' },
  { value: 'wide', label: 'Wide' },
  { value: 'extra-wide', label: 'Extra Wide' },
];

/**
 * Layout controls in the Appearance tab: floating-sidebar icon scale and the
 * content panel's width preset. Both persist through {@link useAppearance} (the
 * shared appearance store) and apply live via CSS custom properties.
 */
export function LayoutSettings() {
  const { appearance, setAppearance } = useAppearance();

  return (
    <div className="space-y-3">
      <p className="text-xs font-medium text-[var(--arc-text-muted)] uppercase tracking-wider flex items-center gap-1.5">
        <PanelLeft className="w-3.5 h-3.5" />
        Layout
      </p>

      <Surface as="div" {...searchable()} className={`space-y-2 ${TILE_PANEL_CLASS}`}>
        <div className="space-y-0.5">
          <p className="text-sm font-medium text-[var(--arc-text-secondary)] flex items-center gap-1.5">
            <PanelLeft className="w-3.5 h-3.5 text-[var(--arc-accent-cyan)]" />
            Sidebar Icon Size
          </p>
          <p className="text-xs text-[var(--arc-text-muted)]">Scale the icons in the floating sidebar dock</p>
        </div>
        <SegmentedControl
          ariaLabel="Sidebar icon size"
          value={appearance.sidebarIconSize}
          options={SIDEBAR_ICON_OPTIONS}
          onChange={(sidebarIconSize) => setAppearance({ sidebarIconSize })}
        />
      </Surface>

      <Surface as="div" {...searchable()} className={`space-y-2 ${TILE_PANEL_CLASS}`}>
        <div className="space-y-0.5">
          <p className="text-sm font-medium text-[var(--arc-text-secondary)] flex items-center gap-1.5">
            <RectangleHorizontal className="w-3.5 h-3.5 text-[var(--arc-accent-purple)]" />
            Workspace Width
          </p>
          <p className="text-xs text-[var(--arc-text-muted)]">How wide the centered content panel floats. It stays capped with balanced gutters on wide and 4K displays rather than filling the screen; wider presets simply raise the cap.</p>
        </div>
        <SegmentedControl
          ariaLabel="Workspace width"
          value={appearance.workspaceWidth}
          options={WORKSPACE_WIDTH_OPTIONS}
          onChange={(workspaceWidth) => setAppearance({ workspaceWidth })}
        />
      </Surface>

      <Surface as="div" {...searchable()} className={`flex items-center justify-between gap-3 ${TILE_PANEL_CLASS}`}>
        <div className="space-y-0.5">
          <p className="text-sm font-medium text-[var(--arc-text-secondary)] flex items-center gap-1.5">
            <Rows3 className="w-3.5 h-3.5 text-[var(--arc-accent-green)]" />
            Compact density
          </p>
          <p className="text-xs text-[var(--arc-text-muted)]">Tighter spacing in lists &amp; grids</p>
        </div>
        <Switch
          aria-label="Compact density"
          checked={appearance.density === 'compact'}
          onCheckedChange={(checked) => setAppearance({ density: checked ? 'compact' : 'comfortable' })}
          className="data-[state=checked]:bg-[var(--arc-accent-green)] data-[state=unchecked]:bg-[var(--arc-border)]"
        />
      </Surface>
    </div>
  );
}
