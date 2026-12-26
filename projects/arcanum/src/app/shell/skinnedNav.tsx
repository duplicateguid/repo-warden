/**
 * The shell's navigation as skin slots. While a presenter's code loads, an empty
 * box of the same size holds its place, so nothing moves when it arrives.
 */
import type { ComponentProps } from 'react';
import { SkinSlot } from '../skins/SkinSlot';
import type { Dock } from './Dock';
import { dockDestinations } from './destinations';
import type { SecondaryRail } from './SecondaryRail';

const DOCK_BOX = 'h-[var(--arc-dock-item)] w-[var(--arc-dock-item)]';

function DockPlaceholder({ destinationContext }: Readonly<ComponentProps<typeof Dock>>) {
  return (
    <nav aria-label="Primary" aria-busy="true" className="flex shrink-0 items-center gap-1">
      {dockDestinations(destinationContext).map((dest) => (
        <span key={dest.id} className={DOCK_BOX} />
      ))}
      <span className="mx-1 h-6 w-px" />
      {/* Settings. */}
      <span className={DOCK_BOX} />
    </nav>
  );
}

function RailPlaceholder() {
  return <div data-rail-placeholder aria-hidden="true" className="w-14 shrink-0 border-r border-transparent lg:w-52" />;
}

export function ShellDock(props: Readonly<ComponentProps<typeof Dock>>) {
  return <SkinSlot name="dock" fallback={<DockPlaceholder {...props} />} {...props} />;
}

export function ShellRail(props: Readonly<ComponentProps<typeof SecondaryRail>>) {
  return <SkinSlot name="secondaryRail" fallback={<RailPlaceholder />} {...props} />;
}
