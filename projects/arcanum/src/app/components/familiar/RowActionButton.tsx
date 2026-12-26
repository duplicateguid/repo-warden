/**
 * One button of a worktree table row, on either table. An action with an icon
 * shows only the icon, and its label as the tooltip.
 */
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
}

export function RowActionButton({ label, accent, icon: Icon, target, onClick, disabled }: Readonly<RowActionButtonProps>) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      title={Icon && label}
      aria-label={`${label}: ${target}`}
      className={accentAction(accent, 'sm')}
    >
      {Icon ? <Icon aria-hidden="true" className="h-3.5 w-3.5" /> : label}
    </button>
  );
}
