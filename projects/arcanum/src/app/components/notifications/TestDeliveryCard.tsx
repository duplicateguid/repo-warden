import { useCallback, useState } from 'react';
import { Send, Check, X } from 'lucide-react';
import {
  ALL_CATEGORIES,
  getCategoryLabel,
  type NotificationCategory,
} from '../../lib/notification-types';
import { sendTestNotification, type TestNotificationResult } from '../../api/notifications';
import { Surface } from '../../skins/primitives/Surface';

/**
 * `desktop` is the server's answer to "may this category raise a desktop
 * popup", which is preference eligibility only: whether a popup is actually
 * raised is decided in the browser from the notification permission, the
 * `desktopWhenHidden` setting and the current tab visibility. A denied
 * permission suppresses the popup outright, and the default suppresses it
 * while the tab is visible, so both conditions are named rather than implying
 * the hidden-tab setting is the only one left.
 */
const DESKTOP_ELIGIBLE_TEXT =
  'Delivered — eligible for a desktop popup, subject to browser notification permission and your hidden-tab setting';

/**
 * Render what the server said it would do, in the user's words rather than
 * field names.
 */
function outcomeText(result: TestNotificationResult): string {
  if (!result.delivered) return 'Suppressed by your current settings';
  if (result.digested) return 'Delivered — held for the next digest';
  if (result.desktop) return DESKTOP_ELIGIBLE_TEXT;
  return 'Delivered to the panel';
}

/**
 * Provokes a real notification per category so the user can confirm the
 * settings do what they claim.
 *
 * The bugs this redesign fixed were invisible ones — a category switch that
 * muted nothing, a desktop toggle that never reached the desktop. Both look
 * identical to "nothing has been emitted yet", which is why they survived so
 * long. The outcome line matters as much as the notification: a suppressed test
 * has to say it was suppressed, or the user is back to guessing.
 */
export function TestDeliveryCard({ disabled }: Readonly<{ disabled: boolean }>) {
  const [pending, setPending] = useState<NotificationCategory | null>(null);
  const [result, setResult] = useState<{ cat: NotificationCategory; text: string; ok: boolean } | null>(null);

  const send = useCallback(async (cat: NotificationCategory) => {
    setPending(cat);
    setResult(null);
    try {
      const res = await sendTestNotification(cat);
      setResult({ cat, text: outcomeText(res), ok: res.delivered });
    } catch {
      setResult({ cat, text: 'Could not send the test notification', ok: false });
    } finally {
      setPending(null);
    }
  }, []);

  return (
    <Surface as="div" className="rounded-lg border border-[var(--arc-border)]/45 p-3.5 space-y-3">
      <p className="text-[11.5px] text-[var(--arc-text-muted)]">
        Send yourself a real notification to confirm a category is getting through.
      </p>
      <div className="flex flex-wrap gap-2">
        {ALL_CATEGORIES.map((cat) => (
          <button
            key={cat}
            type="button"
            disabled={disabled || pending !== null}
            onClick={() => void send(cat)}
            className="inline-flex items-center gap-1.5 rounded-md border border-[var(--arc-border)]/60 px-2.5 py-1.5 text-[11.5px] text-[var(--arc-text-secondary)] transition-colors hover:bg-[var(--arc-bg-surface)] disabled:opacity-40 disabled:cursor-not-allowed"
          >
            <Send className="w-3 h-3" />
            {getCategoryLabel(cat)}
          </button>
        ))}
      </div>
      {result && (
        // <output> carries an implicit role="status", so the role is left
        // native rather than spelled out (Sonar S6819 prefers the element over
        // the ARIA role). The render test asserts getByRole('status').
        <output
          className={`flex items-center gap-1.5 text-[11.5px] ${
            result.ok ? 'text-[var(--arc-accent-green)]' : 'text-[var(--arc-accent-gold)]'
          }`}
        >
          {result.ok ? <Check className="w-3.5 h-3.5" /> : <X className="w-3.5 h-3.5" />}
          <span>
            {getCategoryLabel(result.cat)}: {result.text}
          </span>
        </output>
      )}
    </Surface>
  );
}
