import { memo, useMemo, useState } from 'react';
import { Zap } from 'lucide-react';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@loom/ui/dropdown-menu';
import { useConfirmDialog } from '@loom/ui/confirm-dialog';
import { fleetRunCommand } from '../lib/cantripPalette';
import { TOOLBAR_ICON, TOOLBAR_SECONDARY, toolbarIconButton } from '../lib/controls';
import type { Cantrip } from '../api/client';

interface FleetMenuProps {
  cantrips: Record<string, Cantrip>;
  onRunFleetCantrip: (command: string) => void;
  /** Icon only, for the panel header. */
  compact?: boolean;
}

const FLEET_TITLE = 'Fleet actions — run across all repos';

export const FleetMenu = memo(function FleetMenu({ cantrips, onRunFleetCantrip, compact }: Readonly<FleetMenuProps>) {
  const [open, setOpen] = useState(false);
  const [confirmDialog, confirm] = useConfirmDialog();

  const fleetCantrips = useMemo(() => {
    return Object.entries(cantrips).filter(([, c]) => {
      return c.scope === 'all' && (!c.trigger || c.trigger === 'manual');
    });
  }, [cantrips]);

  // Group by group field
  const groups = useMemo(() => {
    const map = new Map<string, [string, Cantrip][]>();
    for (const [name, cantrip] of fleetCantrips) {
      const group = cantrip.group || 'Fleet';
      if (!map.has(group)) map.set(group, []);
      map.get(group)!.push([name, cantrip]);
    }
    return map;
  }, [fleetCantrips]);

  if (fleetCantrips.length === 0) return null;

  const handleRun = async (name: string, cantrip: Cantrip) => {
    if (cantrip.confirm) {
      const confirmed = await confirm({
        title: 'Run fleet cantrip',
        description: `Run "${cantrip.description || name}" across ALL repos?`,
        confirmLabel: 'Run',
        variant: 'destructive',
      });
      if (!confirmed) return;
    }
    setOpen(false);
    requestAnimationFrame(() => {
      onRunFleetCantrip(fleetRunCommand(name, cantrip.confirm));
    });
  };

  return (
    <>
    {confirmDialog}
    <DropdownMenu open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger asChild>
        <button
          className={compact ? toolbarIconButton() : TOOLBAR_SECONDARY}
          title={FLEET_TITLE}
          aria-label={compact ? FLEET_TITLE : undefined}
        >
          <Zap className={TOOLBAR_ICON} />
          {!compact && 'Fleet'}
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="bg-[var(--arc-bg-deep)] border-[var(--arc-border)] min-w-[220px]"
      >
        {Array.from(groups.entries()).map(([group, items], groupIdx) => (
          <div key={group}>
            {groupIdx > 0 && <DropdownMenuSeparator className="bg-[var(--arc-border)]/50" />}
            <DropdownMenuLabel className="text-[var(--arc-text-tertiary)] text-[10px] uppercase tracking-wider font-normal">
              {group}
            </DropdownMenuLabel>
            {items.map(([name, cantrip]) => (
              <DropdownMenuItem
                key={name}
                onClick={() => handleRun(name, cantrip)}
                className="text-[var(--arc-text-primary)] text-xs focus:bg-[var(--arc-border)] focus:text-[var(--arc-text-primary)] cursor-pointer"
              >
                {cantrip.description || name}
              </DropdownMenuItem>
            ))}
          </div>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
    </>
  );
});
