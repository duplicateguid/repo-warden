import { Plus, Type, Minus, RotateCcw } from 'lucide-react';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@loom/ui/select';
import { TILE_PANEL_CLASS } from '../settingsPanelClasses';
import { SEARCH_SKIP, searchable } from '../settingsSearch';
import { Surface } from '../../skins/primitives/Surface';
import { useAppearance } from '../../context/AppearanceContext';
import { FONT_GROUPS, SIZE_LIMITS, resolveFontStack, clampFontSize, type FontGroup } from '../../lib/fonts';
import { useSkin } from '../../skins/useSkin';

function FontGroupRow({
  group,
  label,
  description,
  fontId,
  size,
  sample,
  onFontChange,
  onSizeChange,
}: Readonly<{
  group: FontGroup;
  label: string;
  description: string;
  fontId: string;
  size: number;
  sample: string;
  onFontChange: (id: string) => void;
  onSizeChange: (size: number) => void;
}>) {
  const limits = SIZE_LIMITS[group];
  const previewStack = resolveFontStack(group, fontId);
  const stepSize = (delta: number) => onSizeChange(clampFontSize(group, size + delta));

  return (
    <Surface as="div" {...searchable()} className={`space-y-2 ${TILE_PANEL_CLASS}`}>
      <div className="space-y-0.5">
        <p className="text-sm font-medium text-[var(--arc-text-secondary)]">{label}</p>
        <p className="text-xs text-[var(--arc-text-muted)]">{description}</p>
      </div>

      <div className="flex items-center gap-2">
        <Select value={fontId} onValueChange={onFontChange}>
          <SelectTrigger className="flex-1" size="sm">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {FONT_GROUPS[group].map((f) => (
              <SelectItem key={f.id} value={f.id} style={{ fontFamily: f.stack }}>
                {f.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        <div className="flex items-center gap-1">
          <button
            type="button"
            aria-label={`Decrease ${label} size`}
            onClick={() => stepSize(-1)}
            disabled={size <= limits.min}
            className="p-1.5 rounded-md bg-[var(--arc-bg-deep)] border border-[var(--arc-border)] text-[var(--arc-text-secondary)] hover:text-[var(--arc-text-primary)] disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
          >
            <Minus className="w-3.5 h-3.5" />
          </button>
          <span className="w-12 text-center text-sm font-mono text-[var(--arc-accent-cyan)] tabular-nums">{size}px</span>
          <button
            type="button"
            aria-label={`Increase ${label} size`}
            onClick={() => stepSize(1)}
            disabled={size >= limits.max}
            className="p-1.5 rounded-md bg-[var(--arc-bg-deep)] border border-[var(--arc-border)] text-[var(--arc-text-secondary)] hover:text-[var(--arc-text-primary)] disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
          >
            <Plus className="w-3.5 h-3.5" />
          </button>
        </div>
      </div>

      <div
        {...SEARCH_SKIP}
        className="px-3 py-2 rounded-md bg-[var(--arc-bg-deep)] border border-[var(--arc-border)]/40 text-[var(--arc-text-primary)] truncate"
        style={{ fontFamily: previewStack, fontSize: `${size}px` }}
      >
        {sample}
      </div>
    </Surface>
  );
}

export function FontSettings() {
  const { appearance, setAppearance, resetFonts } = useAppearance();
  const { cardStyle } = useSkin();

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <p className="text-xs font-medium text-[var(--arc-text-muted)] uppercase tracking-wider flex items-center gap-1.5">
          <Type className="w-3.5 h-3.5" />
          Fonts
        </p>
        <button
          type="button"
          onClick={resetFonts}
          className="flex items-center gap-1 text-[10px] text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-cyan)] transition-colors"
        >
          <RotateCcw className="w-3 h-3" />
          Reset
        </button>
      </div>

      <FontGroupRow
        group="ui"
        label="Interface"
        description="General UI text — labels, buttons, panels"
        fontId={appearance.uiFont}
        size={appearance.uiFontSize}
        sample="The quick brown fox jumps over the lazy dog"
        onFontChange={(id) => setAppearance({ uiFont: id })}
        onSizeChange={(s) => setAppearance({ uiFontSize: s })}
      />
      <FontGroupRow
        group="code"
        label="Code & Output"
        description="Monospace log and command output panes"
        fontId={appearance.codeFont}
        size={appearance.codeFontSize}
        sample="const sum = (a, b) => a + b; // 0123456789"
        onFontChange={(id) => setAppearance({ codeFont: id })}
        onSizeChange={(s) => setAppearance({ codeFontSize: s })}
      />
      <FontGroupRow
        group="terminal"
        label="Terminal"
        description="The integrated terminal emulator"
        fontId={appearance.terminalFont}
        size={appearance.terminalFontSize}
        sample="$ git status --short | grep '^??'"
        onFontChange={(id) => setAppearance({ terminalFont: id })}
        onSizeChange={(s) => setAppearance({ terminalFontSize: s })}
      />
      {cardStyle === 'tarot' && (
        <FontGroupRow
          group="card"
          label="Card title"
          description="Name, label and numerals on Tarot repository cards. The size sets the name; the label scales with it."
          fontId={appearance.cardFont}
          size={appearance.cardFontSize}
          sample="arcanum · The Still · XIV"
          onFontChange={(id) => setAppearance({ cardFont: id })}
          onSizeChange={(s) => setAppearance({ cardFontSize: s })}
        />
      )}
    </div>
  );
}
