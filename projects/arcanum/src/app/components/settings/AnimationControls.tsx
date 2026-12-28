import { Switch } from '@loom/ui/switch';
import { searchable } from '../settingsSearch';
import { Surface } from '../../skins/primitives/Surface';
import { useAppearance } from '../../context/AppearanceContext';
import type { BackgroundGlyphs } from '../../lib/fonts';
import { SegmentedControl } from './SegmentedControl';

const BACKGROUND_GLYPH_OPTIONS: { value: BackgroundGlyphs; label: string }[] = [
  { value: 'auto', label: 'Match cards' },
  { value: 'classic', label: 'Classic' },
  { value: 'arcane', label: 'Arcane' },
];

/** Picks the glyph set the animated background draws. */
export function BackgroundGlyphsControl() {
  const { appearance, setAppearance } = useAppearance();
  return (
    <div {...searchable()} className="flex flex-wrap items-center justify-between gap-3">
      <div className="space-y-0.5">
        <p className="text-sm text-[var(--arc-text-secondary)]">Glyph set</p>
        <p className="text-xs text-[var(--arc-text-muted)]">Classic draws plain shapes and round orbs. Arcane draws ringed sigils and small travelling symbols at the same size, glow and colours. Match cards uses Arcane with Tarot cards.</p>
      </div>
      <SegmentedControl
        ariaLabel="Background glyph set"
        value={appearance.backgroundGlyphs}
        options={BACKGROUND_GLYPH_OPTIONS}
        onChange={(backgroundGlyphs) => setAppearance({ backgroundGlyphs })}
      />
    </div>
  );
}

export function LayerToggle({ icon, label, description, checked, onChange, disabled, color, compact }: Readonly<{
  icon: React.ReactNode;
  label: string;
  description: string;
  checked: boolean;
  onChange: (value: boolean) => void;
  disabled?: boolean;
  color: string;
  compact?: boolean;
}>) {
  return (
    <Surface as="div" {...searchable(compact ? description : '')} className={`flex items-center justify-between ${compact ? 'px-3 py-2' : 'p-3'} rounded-md bg-[var(--arc-bg-surface)]/60 border-[var(--arc-border)]/30 ${disabled ? 'opacity-40' : ''}`}>
      <div className="space-y-0.5 mr-3">
        <span className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
          <span style={{ color }}>{icon}</span>
          {label}
        </span>
        {!compact && <p className="text-xs text-[var(--arc-text-muted)]">{description}</p>}
      </div>
      <Switch
        checked={checked}
        onCheckedChange={onChange}
        disabled={disabled}
        className="data-[state=checked]:bg-[var(--arc-accent-blue)] data-[state=unchecked]:bg-[var(--arc-border)] shrink-0"
      />
    </Surface>
  );
}
