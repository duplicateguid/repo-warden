import { Bell, BellRing } from 'lucide-react';
import { useNotificationContext } from '../../context/NotificationContext';
import type { NotificationData } from '../../lib/notification-types';
import { NotificationPanel } from './NotificationPanel';

interface NotificationBellProps {
  onNavigate?: (repoId: string, tab?: string) => void;
}

/** Severities a reader is expected to *do* something about. */
const ATTENTION_SEVERITIES: ReadonlySet<NotificationData['severity']> = new Set(['error', 'warning']);

/**
 * How many unread notifications actually ask for a decision.
 *
 * A bare "50" on the topbar says nothing a glancer can act on — fifty successful
 * refreshes and fifty failed pulls render identically. The count that changes
 * behaviour is the unread error/warning subset, so it is derived separately and
 * given the loud treatment while the rest stays a quiet tally.
 */
export function countNeedingAttention(notifications: readonly NotificationData[]): number {
  return notifications.filter((n) => !n.read && ATTENTION_SEVERITIES.has(n.severity)).length;
}

/** Cap the badge digits: past 99 the exact value stops being information. */
export function formatBadge(count: number): string {
  if (count > 99) return '99+';
  return String(count);
}

/**
 * Accessible name for the bell. A screen reader announcing "fifty" learns
 * nothing, so the noun ("unread notifications") and the actionable subset both
 * live in the name rather than being left to the glyph.
 */
export function notificationLabel(unread: number, attention: number): string {
  if (unread <= 0) return 'Notifications';
  const noun = unread === 1 ? 'notification' : 'notifications';
  const base = `Notifications, ${unread} unread ${noun}`;
  return attention > 0 ? `${base}, ${attention} needing attention` : base;
}

export function NotificationBell({ onNavigate }: Readonly<NotificationBellProps>) {
  const { notifications, unreadCount, panelOpen, setPanelOpen } = useNotificationContext();
  const hasUnread = unreadCount > 0;
  const attentionCount = countNeedingAttention(notifications);
  const needsAttention = attentionCount > 0;

  const label = notificationLabel(unreadCount, attentionCount);

  // Hue never carries the state on its own (PRODUCT.md): the ringing bell, the
  // accessible name and the tooltip all say "needs attention" as well.
  const badgeTone = needsAttention
    ? 'bg-[var(--arc-accent-red)] text-[var(--arc-bg-deep)]'
    : 'border border-[var(--arc-border)] bg-[var(--arc-bg-surface)] text-[var(--arc-text-secondary)]';

  return (
    <div className="relative">
      <button
        onClick={() => setPanelOpen(!panelOpen)}
        aria-label={label}
        aria-expanded={panelOpen}
        className={`relative p-2 rounded-sm transition-colors duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)] ${
          panelOpen
            ? 'bg-[var(--arc-bg-surface)] text-[var(--arc-text-primary)]'
            : 'text-[var(--arc-text-tertiary)] hover:bg-[var(--arc-bg-surface)] hover:text-[var(--arc-text-primary)]'
        }`}
        title={label}
      >
        {needsAttention ? (
          <BellRing className="w-4 h-4 text-[var(--arc-accent-gold)]" />
        ) : (
          <Bell className="w-4 h-4" />
        )}
        {hasUnread && (
          // Dark-on-accent, not white-on-accent: every theme's `accent-red` is a
          // light signal colour, so white text on it lands near 2.6:1.
          <span
            aria-hidden="true"
            data-testid="notification-badge"
            data-attention={needsAttention ? 'true' : 'false'}
            className={`absolute -top-1.5 -right-1.5 text-[10px] font-bold rounded-full min-w-[16px] h-4 px-1 flex items-center justify-center leading-none ${badgeTone}`}
          >
            {formatBadge(unreadCount)}
          </span>
        )}
      </button>

      {panelOpen && (
        <>
          {/* Backdrop to close panel */}
          <button
            type="button"
            aria-label="Close notifications"
            tabIndex={-1}
            className="fixed inset-0 z-40 cursor-default"
            onClick={() => setPanelOpen(false)}
          />
          <div className="absolute right-0 top-full mt-2 z-50">
            <NotificationPanel
              onNavigate={(repoId, tab) => {
                setPanelOpen(false);
                onNavigate?.(repoId, tab);
              }}
            />
          </div>
        </>
      )}
    </div>
  );
}
