import { useCallback, useState } from 'react';
import { Bell, AlertTriangle, Layers } from 'lucide-react';
import { Switch } from '@loom/ui/switch';
import {
  ALL_CATEGORIES,
  DIGEST_WINDOWS,
  getCategoryLabel,
  type CategoryPreference,
  type DigestWindow,
  type NotificationCategory,
  type NotificationPreferences,
} from '../../lib/notification-types';
import { useNotificationPreferencesEditor } from '../../hooks/useNotificationPreferencesEditor';
import { CategoryMatrixRow } from './CategoryMatrixRow';
import { TestDeliveryCard } from './TestDeliveryCard';
import { searchGroup, searchable } from '../settingsSearch';
import { Surface } from '../../skins/primitives/Surface';

const DELIVERY_TITLE = 'Delivery';

const CATEGORY_META: Record<NotificationCategory, { desc: string; accent: string }> = {
  refresh: { desc: 'Git fetch/pull sweeps and divergence', accent: 'var(--arc-accent-blue)' },
  security: { desc: 'Vulnerability scans and automated fix PRs', accent: 'var(--arc-accent-red)' },
  command: { desc: 'Long-running command completion', accent: 'var(--arc-accent-orange)' },
  system: { desc: 'Daemon lifecycle, self-update and agent sessions waiting for you', accent: 'var(--arc-accent-teal)' },
};

function browserPermission(): NotificationPermission | 'unsupported' {
  if (!('Notification' in globalThis)) return 'unsupported';
  return Notification.permission;
}

// --- Sub-sections (kept small so each stays well under the complexity limit) ---

interface RowCardProps {
  title: string;
  description: string;
  checked: boolean;
  disabled?: boolean;
  onChange: (v: boolean) => void;
}

function ToggleCard({ title, description, checked, disabled, onChange }: Readonly<RowCardProps>) {
  return (
    <Surface as="div" {...searchable()} className="flex items-center justify-between gap-4 p-3 rounded-lg border border-[var(--arc-border)]/40 bg-[var(--arc-bg-surface)]/45">
      <div className="min-w-0">
        <div className="text-[13px] font-medium text-[var(--arc-text-secondary)]">{title}</div>
        <div className="text-[11.5px] text-[var(--arc-text-muted)]">{description}</div>
      </div>
      <Switch
        checked={checked}
        disabled={disabled}
        onCheckedChange={onChange}
        className="data-[state=checked]:bg-[var(--arc-accent-green)] data-[state=unchecked]:bg-[var(--arc-border)] shrink-0"
      />
    </Surface>
  );
}

interface DigestCardProps {
  digest: NotificationPreferences['digest'];
  disabled: boolean;
  onChange: (patch: Partial<NotificationPreferences['digest']>) => void;
}

function DigestCard({ digest, disabled, onChange }: Readonly<DigestCardProps>) {
  return (
    <Surface as="div" className="rounded-lg border border-[var(--arc-accent-purple)]/30 bg-[var(--arc-accent-purple)]/[0.05] p-3.5 space-y-3">
      <div className="flex items-center justify-between gap-4">
        <div className="min-w-0">
          <div className="flex items-center gap-2 text-[13px] font-medium text-[var(--arc-text-secondary)]">
            <Layers className="w-4 h-4 text-[var(--arc-accent-purple)]" />
            Roll notifications up into one per category
          </div>
          <div className="text-[11.5px] text-[var(--arc-text-muted)]">
            Collect everything that arrives inside a window and deliver a single summary per category. Lets you
            keep the floor at info without drowning.
          </div>
        </div>
        <Switch
          checked={digest.enabled}
          disabled={disabled}
          onCheckedChange={(v) => onChange({ enabled: v })}
          className="data-[state=checked]:bg-[var(--arc-accent-purple)] data-[state=unchecked]:bg-[var(--arc-border)] shrink-0"
        />
      </div>

      {digest.enabled && !disabled && (
        <div className="space-y-3 pt-1">
          <div className="flex items-center justify-between gap-4 border-t border-[var(--arc-border)]/30 pt-3">
            <div className="min-w-0">
              <div className="text-[12.5px] text-[var(--arc-text-secondary)]">Digest window</div>
              <div className="text-[11px] text-[var(--arc-text-muted)]">How long to collect before delivering the summary.</div>
            </div>
            <div className="flex gap-0.5 rounded-md bg-[var(--arc-bg-deep)]/70 border border-[var(--arc-border)]/60 p-0.5">
              {DIGEST_WINDOWS.map((w: DigestWindow) => (
                <button
                  key={w}
                  type="button"
                  aria-pressed={digest.window === w}
                  onClick={() => onChange({ window: w })}
                  className={`rounded-[5px] px-3 py-1 text-[11px] font-semibold transition-colors ${
                    digest.window === w
                      ? 'bg-[color-mix(in_oklab,var(--arc-accent-purple)_16%,var(--arc-bg-surface))] text-[var(--arc-text-primary)] ring-1 ring-inset ring-[var(--arc-accent-purple)]/35'
                      : 'text-[var(--arc-text-muted)] hover:text-[var(--arc-text-secondary)]'
                  }`}
                >
                  {w}
                </button>
              ))}
            </div>
          </div>

          <ToggleCardInline
            title="Always break out errors"
            description="Deliver error-severity events immediately instead of holding them for the digest."
            checked={digest.breakOutErrors}
            onChange={(v) => onChange({ breakOutErrors: v })}
          />
          <ToggleCardInline
            title="Digest desktop notifications too"
            description="Off means desktop popups stay per-event; only toasts and the panel are rolled up."
            checked={digest.includeDesktop}
            onChange={(v) => onChange({ includeDesktop: v })}
          />
        </div>
      )}
    </Surface>
  );
}

function ToggleCardInline({ title, description, checked, onChange }: Readonly<Omit<RowCardProps, 'disabled'>>) {
  return (
    <div className="flex items-center justify-between gap-4 border-t border-[var(--arc-border)]/30 pt-3">
      <div className="min-w-0">
        <div className="text-[12.5px] text-[var(--arc-text-secondary)]">{title}</div>
        <div className="text-[11px] text-[var(--arc-text-muted)]">{description}</div>
      </div>
      <Switch
        checked={checked}
        onCheckedChange={onChange}
        className="data-[state=checked]:bg-[var(--arc-accent-purple)] data-[state=unchecked]:bg-[var(--arc-border)] shrink-0"
      />
    </div>
  );
}

/**
 * Settings › Notifications: the master switch, the per-category delivery matrix
 * (severity floor / desktop / on), the global digest card, and delivery
 * fallbacks (desktop-when-hidden, collapse repeats). Replaces the old flat list
 * whose single global severity/desktop pair could not express per-category
 * intent and whose category switches silently did nothing (B1).
 */
export function NotificationSettings() {
  const { prefs, loading, error, save } = useNotificationPreferencesEditor();
  const [permission, setPermission] = useState<NotificationPermission | 'unsupported'>(browserPermission);

  const setEnabled = useCallback((enabled: boolean) => {
    if (prefs) save({ ...prefs, enabled });
  }, [prefs, save]);

  const updateCategory = useCallback((category: NotificationCategory, next: CategoryPreference) => {
    if (!prefs) return;
    save({ ...prefs, categories: { ...prefs.categories, [category]: next } });
  }, [prefs, save]);

  const requestDesktop = useCallback((category: NotificationCategory) => {
    if (!('Notification' in globalThis)) return;
    Notification.requestPermission().then((result) => {
      setPermission(result);
      if (result === 'granted' && prefs) {
        save({
          ...prefs,
          categories: {
            ...prefs.categories,
            [category]: { ...prefs.categories[category], desktop: true },
          },
        });
      }
    }).catch(() => { /* permission prompt dismissed */ });
  }, [prefs, save]);

  const updateDigest = useCallback((patch: Partial<NotificationPreferences['digest']>) => {
    if (prefs) save({ ...prefs, digest: { ...prefs.digest, ...patch } });
  }, [prefs, save]);

  const desktopAvailable = permission === 'granted';

  const rows = ALL_CATEGORIES.map((cat) => ({ cat, meta: CATEGORY_META[cat] }));

  // An unreadable config is shown as an error rather than as editable defaults:
  // saving a fabricated object would overwrite the real one.
  if (error) {
    return (
      <div className="py-16 text-center text-sm text-[var(--arc-text-muted)]">
        Could not load notification preferences. Reload to try again.
      </div>
    );
  }

  if (loading || !prefs) {
    return (
      <div className="flex items-center justify-center py-16">
        <div className="w-6 h-6 border-2 border-[var(--arc-accent-green)] border-t-transparent rounded-full animate-spin" />
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <Surface as="div" {...searchable()} className="flex items-center justify-between gap-4 p-3.5 rounded-lg border border-[var(--arc-accent-green)]/25 bg-[var(--arc-accent-green)]/[0.06]">
        <div className="min-w-0">
          <div className="flex items-center gap-2 text-[13px] font-semibold text-[var(--arc-text-secondary)]">
            <Bell className="w-4 h-4 text-[var(--arc-accent-green)]" />
            Enable notifications
          </div>
          <div className="text-[11.5px] text-[var(--arc-text-muted)]">
            Master switch. Off means no toasts, no desktop popups, no bell badge.
          </div>
        </div>
        <Switch
          checked={prefs.enabled}
          onCheckedChange={setEnabled}
          className="data-[state=checked]:bg-[var(--arc-accent-green)] data-[state=unchecked]:bg-[var(--arc-border)] shrink-0"
        />
      </Surface>

      <div {...searchable()} className="space-y-2">
        <div className="flex items-center gap-2 text-[11px] font-semibold uppercase tracking-wider text-[var(--arc-text-muted)]">
          <AlertTriangle className="w-3.5 h-3.5 text-[var(--arc-accent-gold)]" />
          Per-category delivery
        </div>
        <p className="text-[11.5px] text-[var(--arc-text-muted)]">
          Each category chooses its own severity floor, whether to include success confirmations, and whether it
          may raise a desktop notification. Min severity hides anything quieter than the chosen level. Success is
          a separate switch because it is a kind of outcome, not a level of severity — so "warnings and errors,
          plus successes" and "everything except success confirmations" are both sayable.
        </p>
        <Surface as="div" className="rounded-lg border border-[var(--arc-border)]/45 overflow-hidden">
          <div className="grid grid-cols-[1fr_150px_64px_64px_52px] gap-3 px-3.5 py-2 bg-[var(--arc-bg-surface)]/60 text-[10px] font-semibold uppercase tracking-wide text-[var(--arc-text-muted)]">
            <span>Category</span>
            <span className="text-center">Min severity</span>
            <span className="text-center">Success</span>
            <span className="text-center">Desktop</span>
            <span className="text-center">On</span>
          </div>
          {rows.map(({ cat, meta }) => (
            <CategoryMatrixRow
              key={cat}
              category={cat}
              label={getCategoryLabel(cat)}
              description={meta.desc}
              accent={meta.accent}
              pref={prefs.categories[cat]}
              masterEnabled={prefs.enabled}
              desktopAvailable={desktopAvailable}
              onChange={updateCategory}
              onRequestDesktop={requestDesktop}
            />
          ))}
        </Surface>
      </div>

      <div {...searchable()} className="space-y-2">
        <div className="text-[11px] font-semibold uppercase tracking-wider text-[var(--arc-text-muted)]">Digest mode</div>
        <DigestCard digest={prefs.digest} disabled={!prefs.enabled} onChange={updateDigest} />
      </div>

      <div {...searchGroup(DELIVERY_TITLE)} className="space-y-2">
        <div className="text-[11px] font-semibold uppercase tracking-wider text-[var(--arc-text-muted)]">{DELIVERY_TITLE}</div>
        {permission === 'denied' && (
          <p className="text-[11.5px] text-[var(--arc-accent-red)]">
            Desktop notifications are blocked in your browser. Grant permission in the site settings to use a
            category's desktop column.
          </p>
        )}
        <ToggleCard
          title="Desktop only when tab is hidden"
          description="Suppress desktop popups while the Arcanum tab is focused."
          checked={prefs.desktopWhenHidden}
          disabled={!prefs.enabled}
          onChange={(v) => save({ ...prefs, desktopWhenHidden: v })}
        />
        <ToggleCard
          title="Collapse repeats"
          description="Fold bursts of the same event on the same repo into one. Applies when digest mode is off."
          checked={prefs.collapseRepeats}
          disabled={!prefs.enabled}
          onChange={(v) => save({ ...prefs, collapseRepeats: v })}
        />
      </div>

      <div {...searchable()} className="space-y-2">
        <div className="text-[11px] font-semibold uppercase tracking-wider text-[var(--arc-text-muted)]">Test delivery</div>
        <TestDeliveryCard disabled={!prefs.enabled} />
      </div>
    </div>
  );
}
