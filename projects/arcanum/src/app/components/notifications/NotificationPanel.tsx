import { useCallback, useMemo, memo, type ReactNode } from 'react';
import { useNavigate } from 'react-router';
import { Trash2, Info, AlertTriangle, XCircle, CheckCircle2, Inbox } from 'lucide-react';
import { useNotificationContext } from '../../context/NotificationContext';
import { notificationDeepLink } from '../../lib/deepLinkNavigation';
import type { NotificationData } from '../../lib/notification-types';
import { formatRelativeTime, NOTIFICATION_AGE } from '../../lib/relativeTime';

interface NotificationPanelProps {
  onNavigate?: (repoId: string, tab?: string) => void;
}

function notificationIcon(notification: NotificationData) {
  switch (notification.severity) {
    case 'error':
      return <XCircle className="w-4 h-4 shrink-0 text-[var(--arc-accent-red)]" />;
    case 'warning':
      return <AlertTriangle className="w-4 h-4 shrink-0 text-[var(--arc-accent-gold)]" />;
    case 'success':
      return <CheckCircle2 className="w-4 h-4 shrink-0 text-[var(--arc-accent-green)]" />;
    case 'info':
    default:
      return <Info className="w-4 h-4 shrink-0 text-[var(--arc-accent-cyan)]" />;
  }
}

/**
 * Collapse consecutive notifications that share the same event type AND repoId,
 * keeping the most recent one. Only collapses when they are adjacent after sorting
 * by time descending (i.e. genuine rapid repeats, not unrelated events of the same type).
 */
function collapseRepeats(notifications: NotificationData[]): NotificationData[] {
  if (notifications.length <= 1) return notifications;
  const result: NotificationData[] = [notifications[0]];
  for (let i = 1; i < notifications.length; i++) {
    const prev = result.at(-1)!;
    const cur = notifications[i];
    const sameSource = !!cur.repoId && cur.repoId === prev.repoId;
    if (cur.type === prev.type && sameSource) {
      continue; // skip — prev (more recent) is already in result
    }
    result.push(cur);
  }
  return result;
}

export function NotificationPanel({ onNavigate }: Readonly<NotificationPanelProps>) {
  const { notifications, deleteNotifications, isLoading, setPanelOpen } = useNotificationContext();
  const navigate = useNavigate();

  // The panel deliberately has no category filter. Each row already carries a
  // severity icon, title, detail, repo and timestamp, which is enough to tell
  // notifications apart -- so a tab per category was pure chrome, and with five
  // categories the bar had started to scroll horizontally, costing a row of
  // vertical space to show nothing the rows did not already say.
  const visible = useMemo(() => collapseRepeats(notifications), [notifications]);

  // A row that carries its own deep link routes there directly. Without this,
  // an event's actionUrl is inert data: rows fell back to the repo-detail
  // handler or, with no repoId at
  // all, were not clickable. The panel closes itself first: the bell stays
  // mounted across route changes, so a deep link that only navigates would
  // leave the panel and its backdrop hanging over the destination. The
  // repo-detail path needs no such call, since the bell's onNavigate wrapper
  // already closes the panel there.
  const openActionUrl = useCallback((url: string) => {
    setPanelOpen(false);
    navigate(url);
  }, [navigate, setPanelOpen]);

  const handleClear = useCallback(() => {
    if (notifications.length === 0) return;
    deleteNotifications(notifications.map(n => n.id));
  }, [notifications, deleteNotifications]);

  let notificationList: ReactNode;
  if (isLoading) {
    notificationList = (
      <div className="flex items-center justify-center py-12">
        <div className="w-5 h-5 border-2 border-[var(--arc-accent-cyan)] border-t-transparent rounded-full animate-spin" />
      </div>
    );
  } else if (visible.length === 0) {
    notificationList = (
      <div className="flex flex-col items-center justify-center py-12 gap-2 text-[var(--arc-text-tertiary)]">
        <Inbox className="w-8 h-8 opacity-40" />
        <p className="text-sm">No notifications</p>
      </div>
    );
  } else {
    notificationList = visible.map(notification => (
      <NotificationRow
        key={notification.id}
        notification={notification}
        onNavigate={onNavigate}
        onOpenActionUrl={openActionUrl}
      />
    ));
  }

  return (
    <div className="w-[380px] bg-[var(--arc-bg-deep)] border border-[var(--arc-border)] rounded-lg shadow-xl overflow-hidden">
      {/* Header */}
      <div className="flex items-center justify-between px-4 py-3 border-b border-[var(--arc-border)]">
        <h3 className="text-sm font-semibold text-[var(--arc-text-primary)]">Notifications</h3>
        {visible.length > 0 && (
          <button
            onClick={handleClear}
            className="flex items-center gap-1 text-xs text-[var(--arc-text-tertiary)] hover:text-[var(--arc-accent-red)] transition-colors"
          >
            <Trash2 className="w-3.5 h-3.5" />
            Clear all
          </button>
        )}
      </div>

      {/* Notification list — visible scrollbar */}
      <div
        className="overflow-y-auto"
        style={{ maxHeight: '400px', scrollbarWidth: 'thin', scrollbarColor: 'var(--arc-border) transparent' }}
      >
        {notificationList}
      </div>
    </div>
  );
}

// --- Individual row ---

interface NotificationRowProps {
  notification: NotificationData;
  onNavigate?: (repoId: string, tab?: string) => void;
  onOpenActionUrl: (url: string) => void;
}

// Memoized so a panel re-render does not re-render every row; only rows whose
// notification/onNavigate identity changed re-render.
const NotificationRow = memo(function NotificationRow(
  { notification, onNavigate, onOpenActionUrl }: Readonly<NotificationRowProps>,
) {
  const { title, detail, repoId, actionUrl, timestamp, read, metadata } = notification;
  const displayTitle = title;
  const displayDetail = detail;
  // An explicit deep link is the publisher naming its own destination, so it
  // wins over the repo-detail fallback inferred from repoId. Only app-relative
  // paths are followed; `notificationDeepLink` owns that rule so this row and
  // the toast/OS-popup paths cannot disagree about what is followable.
  const deepLink = notificationDeepLink(actionUrl);
  const interactive = Boolean(deepLink) || Boolean(repoId && onNavigate);

  const handleClick = () => {
    if (deepLink) {
      onOpenActionUrl(deepLink);
      return;
    }
    if (repoId && onNavigate) {
      // Prefer explicit metadata tab; fall back to inferring from notification type
      const tab = metadata?.tab || (notification.type.startsWith('security.') ? 'security' : undefined);
      onNavigate(repoId, tab);
    }
  };

  let unreadClassName = '';
  if (!read) {
    unreadClassName = 'bg-[var(--arc-accent-cyan)]/[0.03]';
  }
  const className = `flex gap-3 px-4 py-2.5 border-b border-[var(--arc-border)]/50 transition-colors ${
    interactive ? 'cursor-pointer hover:bg-[var(--arc-bg-surface)]' : ''
  } ${unreadClassName}`;

  const content = (
    <>
      <div className="pt-0.5">{notificationIcon(notification)}</div>
      <div className="flex-1 min-w-0">
        <div className="flex items-start justify-between gap-2">
          <p className={`text-xs leading-snug line-clamp-2 ${read ? 'text-[var(--arc-text-secondary)]' : 'font-medium text-[var(--arc-text-primary)]'}`}>
            {displayTitle}
          </p>
          {!read && (
            <span className="mt-1 w-1.5 h-1.5 rounded-full shrink-0 bg-[var(--arc-accent-cyan)]" />
          )}
        </div>
        {displayDetail && (
          <p className="text-[11px] text-[var(--arc-text-tertiary)] mt-0.5 line-clamp-1">{displayDetail}</p>
        )}
        <div className="flex items-center gap-2 mt-0.5">
          {repoId && (
            <span className="text-[10px] text-[var(--arc-accent-blue)] font-medium">{repoId}</span>
          )}
          <span className="text-[10px] text-[var(--arc-text-tertiary)]">{formatRelativeTime(timestamp, NOTIFICATION_AGE)}</span>
        </div>
      </div>
    </>
  );

  if (interactive) {
    return (
      <button type="button" onClick={handleClick} className={`${className} w-full text-left`}>
        {content}
      </button>
    );
  }

  return (
    <div className={className}>
      {content}
    </div>
  );
});
