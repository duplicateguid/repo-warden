import type { ReactNode } from 'react';
import { Search } from 'lucide-react';
import { NotificationBell } from '../components/notifications/NotificationBell';
import { useShell } from './ShellContext';
import { SummonsIndicator } from './SummonsIndicator';

interface PanelHeaderProps {
  /** Active destination label (left-aligned title). Overridden by topbar meta title. */
  title: string;
  /** Notification deep-link handler (forwarded to NotificationBell). */
  onNotificationNavigate?: (repoId: string, tab?: string) => void;
  /** Current build version, shown in the Arcanum sigil's tooltip when known. */
  buildVersion?: string;
  /** Primary navigation, rendered to the left of the search box. */
  navigation?: ReactNode;
  /** App-wide status (such as a running docs server), shown after the title. */
  status?: ReactNode;
  /** How many agent sessions are waiting for the user; the count is hidden at zero. */
  summons?: number;
}

/**
 * The header at the top of the floating content panel. From the left: the
 * Arcanum sigil, the active destination title with its contextual
 * subtitle/count, the active view's own actions, and any app-wide status; then, pushed right, the primary
 * navigation, the shared search box (when the destination opts in), the
 * Summons count (while agent sessions are waiting) and the notification bell.
 *
 * Search visibility, placeholder, title override, and subtitle are published by
 * the active destination via `ShellContext`/`useTopbar`.
 */
export function PanelHeader({ title, onNotificationNavigate, buildVersion, navigation, status, summons = 0 }: Readonly<PanelHeaderProps>) {
  const { searchQuery, setSearchQuery, topbarMeta, setTopbarSlot } = useShell();
  const logoLabel = buildVersion ? `Arcanum v${buildVersion}` : 'Arcanum';

  return (
    <header className="flex items-center gap-4 shrink-0 px-6 pt-4 pb-3">
      <a href="/" title={logoLabel} aria-label={logoLabel} className="shrink-0 rounded-lg">
        <img
          src="/arcanum-logo.png"
          alt="Arcanum"
          className="h-8 w-8 drop-shadow-[0_0_10px_rgba(125,207,255,0.35)]"
        />
      </a>
      {/* Holds its width so the counts stay readable; the search box gives way first. */}
      <div className="flex min-w-0 max-w-[45%] shrink-0 items-baseline gap-2.5">
        <h1 className="text-xl font-semibold tracking-[-0.01em] text-[var(--arc-text-primary)] shrink-0 max-w-[24rem] truncate">
          {topbarMeta.title ?? title}
        </h1>
        {topbarMeta.subtitle && (
          <span className="text-xs text-[var(--arc-text-tertiary)] truncate whitespace-nowrap">{topbarMeta.subtitle}</span>
        )}
      </div>

      <div ref={setTopbarSlot} data-testid="topbar-actions" className="flex shrink-0 items-center gap-2 empty:hidden" />

      {status}

      <div className="flex-1" />

      {navigation}

      {topbarMeta.showSearch && (
        <div className="relative w-full max-w-[16rem]">
          <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 w-4 h-4 text-[var(--arc-accent-cyan)]" />
          <input
            type="text"
            aria-label="Search"
            placeholder={topbarMeta.searchPlaceholder ?? 'Search…'}
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            onKeyDown={(e) => {
              // Escape clears a non-empty query and keeps focus; on an empty
              // field it falls through so the browser can blur as usual.
              if (e.key !== 'Escape' || searchQuery === '') return;
              e.preventDefault();
              setSearchQuery('');
            }}
            className="w-full h-9 pl-8 pr-3 rounded-md bg-[var(--arc-bg-alt)]/80 border border-[var(--arc-border)] text-sm text-[var(--arc-text-primary)] placeholder:text-[var(--arc-text-tertiary)] focus:border-[var(--arc-accent-cyan)] transition-colors duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)]"
          />
        </div>
      )}

      <SummonsIndicator count={summons} />
      <NotificationBell onNavigate={onNotificationNavigate} />
    </header>
  );
}
