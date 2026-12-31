import { useState } from 'react';
import { Scale } from 'lucide-react';
import { BLOCK_PANEL_CLASS } from '../settingsPanelClasses';
import { searchable } from '../settingsSearch';
import { Surface } from '../../skins/primitives/Surface';
import { DEFAULT_WEIGHT_BUDGET_TOKENS, MIN_WEIGHT_BUDGET_TOKENS } from './settingsValues';
import type { SaveConfig } from './useSettingsConfig';

/** The budget a typed text asks for, or null when it is not a number. */
function parseBudget(text: string): number | null {
  const value = Math.floor(Number(text));
  if (text.trim() === '' || !Number.isFinite(value)) return null;
  return Math.max(value, MIN_WEIGHT_BUDGET_TOKENS);
}

/** The weight budget of the instructions report, saved when the field is left. */
export function WeightBudgetField({ saved = DEFAULT_WEIGHT_BUDGET_TOKENS, saveConfig }: Readonly<{ saved?: number; saveConfig: SaveConfig }>) {
  // Null while nothing is typed, so that the field follows the saved value.
  const [draft, setDraft] = useState<string | null>(null);

  const commit = async () => {
    if (draft === null) return;
    const budget = parseBudget(draft);
    if (budget !== null && budget !== saved) {
      setDraft(String(budget));
      await saveConfig({ instructions: { weight_budget_tokens: budget } });
    }
    setDraft(null);
  };

  return (
    <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-2`}>
      <label htmlFor="settings-weight-budget" className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
        <Scale className="w-4 h-4 text-[var(--arc-accent-cyan)]" />
        Instruction weight budget
      </label>
      <input
        id="settings-weight-budget"
        type="number"
        min={MIN_WEIGHT_BUDGET_TOKENS}
        step={500}
        value={draft ?? String(saved)}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={() => { void commit(); }}
        onKeyDown={(e) => { if (e.key === 'Enter') e.currentTarget.blur(); }}
        className="w-32 px-3 py-2 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)] text-[var(--arc-text-primary)] focus:outline-none focus:border-[var(--arc-accent-cyan)] focus:ring-1 focus:ring-[var(--arc-accent-cyan)]/30 transition-colors text-sm font-mono"
      />
      <p className="text-xs text-[var(--arc-text-muted)]">
        About how many tokens of your own instructions a session may start with before the Instructions tab
        reports Weight. At least {MIN_WEIGHT_BUDGET_TOKENS.toLocaleString('en-US')}.
      </p>
    </Surface>
  );
}
