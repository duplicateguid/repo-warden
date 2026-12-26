import { useLocation } from 'react-router';
import type { ReactNode } from 'react';
import { PanelHeader } from './PanelHeader';
import { ShellDock } from './skinnedNav';
import { resolveActiveDestination, type DestinationContext } from './destinations';
import { OpenSurfaces } from '../skins/primitives/Surface';

interface AppShellProps {
  /** Plugin context used to gate destinations and resolve the active title. */
  destinationContext: DestinationContext;
  /** Notification deep-link handler forwarded to the panel header bell. */
  onNotificationNavigate?: (repoId: string, tab?: string) => void;
  /** Current build version, forwarded to the header's Arcanum sigil tooltip. */
  buildVersion?: string;
  /** App-wide status shown in the header after the title. */
  status?: ReactNode;
  /** How many agent sessions are waiting for the user, for the header's Summons count. */
  summons?: number;
  /** Active destination route content. */
  children: ReactNode;
}

/**
 * The application shell: one floating, centered glass content panel hovering
 * over the arcane background animation.
 *
 * Inside the panel, the {@link PanelHeader} carries the Arcanum sigil, the
 * active destination title, the primary navigation ({@link ShellDock}), the shared
 * search, the Summons count and the notification bell; the routed destination content scrolls
 * below it. The active destination (and therefore the header title) is derived
 * from the current pathname via the destination registry, so adding a
 * destination never requires touching the shell.
 */
export function AppShell({
  destinationContext,
  onNotificationNavigate,
  buildVersion,
  status,
  summons,
  children,
}: Readonly<AppShellProps>) {
  const location = useLocation();
  const active = resolveActiveDestination(location.pathname, destinationContext);

  return (
    <div className="flex h-screen w-screen overflow-hidden items-stretch justify-center gap-3 sm:gap-4 p-2 sm:p-3">
      <div
        data-shell-content
        className="flex flex-col min-w-0 w-full max-w-[var(--arc-workspace-max)] arc-glass-content rounded-xl border border-[var(--arc-border)] shadow-[0_10px_40px_rgba(0,0,0,0.35)] overflow-hidden"
      >
        <PanelHeader
          title={active.label}
          onNotificationNavigate={onNotificationNavigate}
          buildVersion={buildVersion}
          navigation={<ShellDock destinationContext={destinationContext} />}
          status={status}
          summons={summons}
        />
        <main className="flex-1 min-h-0 overflow-y-auto relative">
          <OpenSurfaces>{children}</OpenSurfaces>
        </main>
      </div>
    </div>
  );
}
