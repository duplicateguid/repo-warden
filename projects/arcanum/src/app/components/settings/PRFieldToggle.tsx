import { Switch } from '@loom/ui/switch';
import { BLOCK_PANEL_CLASS } from '../settingsPanelClasses';
import { searchable } from '../settingsSearch';
import { Surface } from '../../skins/primitives/Surface';

export function PRFieldToggle({ label, description, checked, onChange, color }: Readonly<{
  label: string;
  description: string;
  checked: boolean;
  onChange: (value: boolean) => void;
  color: string;
}>) {
  return (
    <Surface as="div" {...searchable()} className={`flex items-center justify-between ${BLOCK_PANEL_CLASS}`}>
      <div className="space-y-0.5 mr-3">
        <span className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
          <span className="w-2 h-2 rounded-full shrink-0" style={{ backgroundColor: color }} />
          {label}
        </span>
        <p className="text-xs text-[var(--arc-text-muted)]">{description}</p>
      </div>
      <Switch
        checked={checked}
        onCheckedChange={onChange}
        className="data-[state=checked]:bg-[var(--arc-accent-blue)] data-[state=unchecked]:bg-[var(--arc-border)] shrink-0"
      />
    </Surface>
  );
}
