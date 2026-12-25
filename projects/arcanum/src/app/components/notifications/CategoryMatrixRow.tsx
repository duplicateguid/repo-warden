import { memo } from 'react';
import { Switch } from '@loom/ui/switch';
import {
  SEVERITY_FLOORS,
  type CategoryPreference,
  type NotificationCategory,
  type Severity,
} from '../../lib/notification-types';

const SEVERITY_ACTIVE: Record<Severity, string> = {
  info: 'bg-[color-mix(in_oklab,var(--arc-accent-cyan)_16%,var(--arc-bg-surface))] text-[var(--arc-text-primary)] ring-1 ring-inset ring-[var(--arc-accent-cyan)]/40',
  success: 'bg-[color-mix(in_oklab,var(--arc-accent-green)_16%,var(--arc-bg-surface))] text-[var(--arc-text-primary)] ring-1 ring-inset ring-[var(--arc-accent-green)]/40',
  warning: 'bg-[color-mix(in_oklab,var(--arc-accent-gold)_16%,var(--arc-bg-surface))] text-[var(--arc-text-primary)] ring-1 ring-inset ring-[var(--arc-accent-gold)]/40',
  error: 'bg-[color-mix(in_oklab,var(--arc-accent-red)_16%,var(--arc-bg-surface))] text-[var(--arc-text-primary)] ring-1 ring-inset ring-[var(--arc-accent-red)]/40',
};

interface SeveritySegmentedProps {
  value: Severity;
  disabled: boolean;
  onChange: (value: Severity) => void;
}

function SeveritySegmented({ value, disabled, onChange }: Readonly<SeveritySegmentedProps>) {
  return (
    <div className="flex gap-0.5 rounded-md bg-[var(--arc-bg-deep)]/70 border border-[var(--arc-border)]/60 p-0.5">
      {SEVERITY_FLOORS.map((sev) => {
        const active = value === sev;
        return (
          <button
            key={sev}
            type="button"
            aria-pressed={active}
            disabled={disabled}
            onClick={() => onChange(sev)}
            className={`flex-1 rounded-[5px] px-1.5 py-1 text-[10.5px] font-semibold capitalize transition-colors disabled:opacity-50 disabled:cursor-not-allowed ${
              active
                ? SEVERITY_ACTIVE[sev]
                : 'text-[var(--arc-text-muted)] hover:text-[var(--arc-text-secondary)]'
            }`}
          >
            {sev}
          </button>
        );
      })}
    </div>
  );
}

export interface CategoryMatrixRowProps {
  category: NotificationCategory;
  label: string;
  description: string;
  accent: string;
  count?: number;
  pref: CategoryPreference;
  masterEnabled: boolean;
  desktopAvailable: boolean;
  onChange: (category: NotificationCategory, next: CategoryPreference) => void;
  onRequestDesktop: (category: NotificationCategory) => void;
}

/**
 * One row of the per-category delivery matrix: severity floor, desktop opt-in
 * and the master on/off for the category. Extracted so the settings panel does
 * not inline five columns of branching (keeps its complexity in bounds).
 */
export const CategoryMatrixRow = memo(function CategoryMatrixRow({
  category,
  label,
  description,
  accent,
  count,
  pref,
  masterEnabled,
  desktopAvailable,
  onChange,
  onRequestDesktop,
}: Readonly<CategoryMatrixRowProps>) {
  const controlsDisabled = !masterEnabled || !pref.enabled;

  const handleDesktop = (next: boolean) => {
    if (next && !desktopAvailable) {
      onRequestDesktop(category);
      return;
    }
    onChange(category, { ...pref, desktop: next });
  };

  return (
    <div
      data-testid={`category-row-${category}`}
      className={`grid grid-cols-[1fr_150px_64px_64px_52px] items-center gap-3 px-3.5 py-2.5 border-b border-[var(--arc-border)]/30 last:border-b-0 ${
        pref.enabled ? '' : 'opacity-50'
      }`}
    >
      <div className="flex items-center gap-2.5 min-w-0">
        <span className="w-1.5 h-1.5 rounded-full shrink-0" style={{ background: accent }} />
        <div className="min-w-0">
          <div className="text-[13px] font-medium text-[var(--arc-text-secondary)]">{label}</div>
          <div className="text-[11px] text-[var(--arc-text-muted)] truncate">{description}</div>
        </div>
        {count !== undefined && (
          <span className="text-[10px] text-[var(--arc-text-muted)] border border-[var(--arc-border)]/70 rounded-full px-1.5 py-px shrink-0">
            {count}
          </span>
        )}
      </div>

      <SeveritySegmented
        value={pref.minSeverity}
        disabled={controlsDisabled}
        onChange={(minSeverity) => onChange(category, { ...pref, minSeverity })}
      />

      <div className="flex justify-center">
        <Switch
          checked={pref.includeSuccess}
          onCheckedChange={(includeSuccess) => onChange(category, { ...pref, includeSuccess })}
          disabled={controlsDisabled}
          aria-label={`${label} success notifications`}
          className="data-[state=checked]:bg-[var(--arc-accent-green)] data-[state=unchecked]:bg-[var(--arc-border)]"
        />
      </div>

      <div className="flex justify-center">
        <Switch
          checked={pref.desktop}
          onCheckedChange={handleDesktop}
          disabled={controlsDisabled}
          aria-label={`${label} desktop notifications`}
          className="data-[state=checked]:bg-[var(--arc-accent-green)] data-[state=unchecked]:bg-[var(--arc-border)]"
        />
      </div>

      <div className="flex justify-center">
        <Switch
          checked={pref.enabled}
          onCheckedChange={(enabled) => onChange(category, { ...pref, enabled })}
          disabled={!masterEnabled}
          aria-label={`${label} notifications`}
          className="data-[state=checked]:bg-[var(--arc-accent-green)] data-[state=unchecked]:bg-[var(--arc-border)]"
        />
      </div>
    </div>
  );
});
