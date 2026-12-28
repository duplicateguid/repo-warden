import { Tag } from 'lucide-react';
import { Switch } from '@loom/ui/switch';
import { CardLabelSettings } from '../CardLabelSettings';
import { SkinPicker } from '../SkinPicker';
import { TILE_PANEL_CLASS } from '../settingsPanelClasses';
import { searchable } from '../settingsSearch';
import { Surface } from '../../skins/primitives/Surface';
import { useAppearance } from '../../context/AppearanceContext';
import { useSkin } from '../../skins/useSkin';

export const SKIN_LABEL = 'Style';

/** Repository-card display options in the Appearance tab. */
export function RepoCardSettings() {
  const { appearance, setAppearance } = useAppearance();
  const skin = useSkin();

  return (
    <div className="space-y-3">
      <Surface as="div" {...searchable()} className={TILE_PANEL_CLASS}>
        <SkinPicker
          ariaLabel={SKIN_LABEL}
          selected={appearance.skin}
          onSelect={(value) => setAppearance({ skin: value })}
        />
      </Surface>

      {skin.cardStyle === 'tarot' && <CardLabelSettings />}

      <Surface as="div" {...searchable()} className={`flex items-center justify-between gap-3 ${TILE_PANEL_CLASS}`}>
        <div className="space-y-0.5">
          <p className="text-sm font-medium text-[var(--arc-text-secondary)] flex items-center gap-1.5">
            <Tag className="w-3.5 h-3.5 text-[var(--arc-accent-purple)]" />
            Show version
          </p>
          <p className="text-xs text-[var(--arc-text-muted)]">Display the resolved repo version (from version.yaml, falling back to <code>gol repo-version</code>) on each card</p>
        </div>
        <Switch
          aria-label="Show repo version on cards"
          checked={appearance.showVersion}
          onCheckedChange={(showVersion) => setAppearance({ showVersion })}
          className="data-[state=checked]:bg-[var(--arc-accent-purple)] data-[state=unchecked]:bg-[var(--arc-border)]"
        />
      </Surface>
    </div>
  );
}
