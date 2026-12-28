import { SwatchBook } from 'lucide-react';
import { searchable } from '../settingsSearch';
import { useTheme } from '../../context/ThemeContext';
import { THEMES, THEME_IDS } from '../../lib/themes';

export function ThemePicker() {
  const { themeId, setThemeId } = useTheme();
  return (
    <div {...searchable()} className="space-y-3">
      <p className="text-xs font-medium text-[var(--arc-text-muted)] uppercase tracking-wider flex items-center gap-1.5">
        <SwatchBook className="w-3.5 h-3.5" />
        Theme
      </p>
      <div className="grid grid-cols-3 gap-2">
        {THEME_IDS.map((id) => {
          const t = THEMES[id];
          const active = themeId === id;
          const swatches = [t.accentBlue, t.accentCyan, t.accentPurple, t.accentGreen, t.accentGold];
          return (
            <button
              key={id}
              onClick={() => setThemeId(id)}
              className={`p-3 rounded-lg border text-left transition-all ${
                active
                  ? 'bg-[var(--arc-accent-blue)]/10 border-[var(--arc-accent-blue)]/60 ring-1 ring-[var(--arc-accent-blue)]/30'
                  : 'bg-[var(--arc-bg-surface)]/60 border-[var(--arc-border)]/30 hover:border-[var(--arc-border)]'
              }`}
            >
              <span className={`text-xs font-medium ${active ? 'text-[var(--arc-accent-blue)]' : 'text-[var(--arc-text-secondary)]'}`}>
                {t.label}
              </span>
              <p className="text-[10px] text-[var(--arc-text-muted)] mt-0.5 leading-tight">{t.description}</p>
              <div className="flex gap-1 mt-2">
                {swatches.map((color) => (
                  <span
                    key={color}
                    className="w-4 h-4 rounded-full border border-black/20"
                    style={{ backgroundColor: color }}
                  />
                ))}
              </div>
            </button>
          );
        })}
      </div>
    </div>
  );
}
