/**
 * One button of a worktree table row or of a familiar's details. An action with an icon
 * shows only the icon, and its label as the tooltip.
 */
import type { Session } from '../../api/client';
import { Terminal, type LucideIcon } from 'lucide-react';
import { accentAction, type AccentName } from '../../lib/controls';

export interface RowActionLook {
  label: string;
  accent: AccentName;
  icon?: LucideIcon;
}

export const TERMINAL_ACTION: RowActionLook = { label: 'Open terminal', accent: 'cyan', icon: Terminal };

interface RowActionButtonProps extends RowActionLook {
  /** The row the button acts on, to tell the rows' buttons apart by name. */
  target: string;
  onClick: () => void;
  disabled?: boolean;
  /** Why the button is disabled; its tooltip then. */
  reason?: string;
}

export function RowActionButton({ label, accent, icon: Icon, target, onClick, disabled, reason }: Readonly<RowActionButtonProps>) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      title={reason ?? (Icon && label)}
      aria-label={`${label}: ${target}`}
      className={accentAction(accent, 'sm')}
    >
      {Icon ? <Icon aria-hidden="true" className="h-3.5 w-3.5" /> : label}
    </button>
  );
}

const OPEN_LABEL = 'Open';
const OPEN_IN_APP = 'Open in the Claude app';
/** Every listed session is live, so no window is opened for a terminal one. */
const SHOW_RUNNING = 'Show where it is running';
/** The desktop app shows the session with this id, and does nothing to it. */
const APP_SESSION_LINK = 'claude://code/continue?session=';

export const appSessionLink = (hostSessionId: string) => `${APP_SESSION_LINK}${encodeURIComponent(hostSessionId)}`;

interface OpenSessionButtonProps {
  session: Session;
  /** The row the button acts on, to tell the rows' buttons apart by name. */
  target: string;
  /** Opens a session that is not the desktop app's. */
  onOpen: () => void;
}

/** A session's one button: a link into the desktop app for a session it runs. */
export function OpenSessionButton({ session, target, onOpen }: Readonly<OpenSessionButtonProps>) {
  const look = { 'aria-label': `${OPEN_LABEL}: ${target}`, className: accentAction('purple', 'sm') };
  if (session.hostSessionId) {
    return (
      <a href={appSessionLink(session.hostSessionId)} title={OPEN_IN_APP} {...look}>
        {OPEN_LABEL}
      </a>
    );
  }
  return (
    <button type="button" onClick={onOpen} title={SHOW_RUNNING} {...look}>
      {OPEN_LABEL}
    </button>
  );
}
