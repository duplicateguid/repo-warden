import { NavLink } from 'react-router';
import { Settings } from 'lucide-react';
import { dockDestinations, type Destination, type DestinationContext } from './destinations';

interface DockProps {
  /** Plugin context used to gate destinations. */
  destinationContext: DestinationContext;
}

const DOCK_ITEM_BASE =
  'group relative flex items-center justify-center w-[var(--arc-dock-item)] h-[var(--arc-dock-item)] rounded-lg ' +
  'transition-colors duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)]';

function dockItemClass(active: boolean): string {
  return active
    ? `${DOCK_ITEM_BASE} bg-[var(--arc-accent-cyan)]/15 text-[var(--arc-accent-cyan)] ring-1 ring-[var(--arc-accent-cyan)]/50`
    // Tertiary, not muted: these are the app's primary navigation. An icon needs
    // 3:1 against its surface to be identifiable, and muted clears that in only
    // one of the eight themes.
    : `${DOCK_ITEM_BASE} text-[var(--arc-text-tertiary)] hover:bg-[var(--arc-bg-surface)] hover:text-[var(--arc-text-primary)]`;
}

/** The cyan run-indicator bar shown under the active dock item. */
function RunIndicator() {
  return (
    <span className="absolute -bottom-[5px] left-1/2 -translate-x-1/2 w-5 h-[3px] rounded-full bg-[var(--arc-accent-cyan)]" />
  );
}

/** A routable destination rendered as an icon-only navigation link. */
function DestinationLink({ dest }: Readonly<{ dest: Destination }>) {
  const Icon = dest.icon;
  return (
    <NavLink
      to={`/${dest.path}`}
      end={dest.end}
      title={dest.label}
      aria-label={dest.label}
      data-destination={dest.id}
      className={({ isActive }) => dockItemClass(isActive)}
    >
      {({ isActive }) => (
        <>
          {isActive && <RunIndicator />}
          <Icon className="w-[var(--arc-dock-icon)] h-[var(--arc-dock-icon)] shrink-0" />
        </>
      )}
    </NavLink>
  );
}

/**
 * The primary navigation: an icon-only horizontal row that sits in the panel
 * header, to the left of the search box. Destination icons come from the
 * registry (`dockDestinations`); Settings is last, after a divider.
 *
 * The active destination shows a cyan highlight pill plus a run-indicator bar
 * underneath. Because items are icon-only, every control carries an
 * `aria-label` and a `title` tooltip so its accessible name is the destination
 * label.
 */
export function Dock({ destinationContext }: Readonly<DockProps>) {
  const destinations = dockDestinations(destinationContext);

  return (
    <nav aria-label="Primary" className="flex shrink-0 items-center gap-1">
      {destinations.map((dest) => (
        <DestinationLink key={dest.id} dest={dest} />
      ))}

      <hr className="h-6 w-px bg-[var(--arc-border)] border-0 mx-1 my-0" />

      <NavLink
        to="/settings"
        title="Settings"
        aria-label="Settings"
        data-destination="settings"
        className={({ isActive }) => dockItemClass(isActive)}
      >
        {({ isActive }) => (
          <>
            {isActive && <RunIndicator />}
            <Settings className="w-[var(--arc-dock-icon)] h-[var(--arc-dock-icon)] shrink-0" />
          </>
        )}
      </NavLink>
    </nav>
  );
}
