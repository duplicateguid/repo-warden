/** The buttons of a familiar's details. */
import type { Session } from '../../api/client';
import { accentAction, type AccentName } from '../../lib/controls';

interface RowActionButtonProps {
  label: string;
  accent: AccentName;
  /** The row the button acts on, to tell the rows' buttons apart by name. */
  target: string;
  onClick: () => void;
  disabled?: boolean;
  /** Why the button is disabled; its tooltip then. */
  reason?: string;
}

export function RowActionButton({ label, accent, target, onClick, disabled, reason }: Readonly<RowActionButtonProps>) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      title={reason}
      aria-label={`${label}: ${target}`}
      className={accentAction(accent, 'sm')}
    >
      {label}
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
