/** One toggle of the Familiars filter bar. */
import type { ReactNode } from 'react';
import { toolbarToggle } from '../../lib/controls';

interface PillProps {
  pressed: boolean;
  onClick: () => void;
  disabled?: boolean;
  children: ReactNode;
}

export function Pill({ pressed, onClick, disabled, children }: Readonly<PillProps>) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      onClick={onClick}
      disabled={disabled}
      className={`${toolbarToggle(pressed)} !h-7 !gap-1.5 !px-2.5 !text-[11px] disabled:opacity-35`}
    >
      {children}
    </button>
  );
}
