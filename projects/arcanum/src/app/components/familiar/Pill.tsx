/** One toggle of the Familiars filter bar. */
import type { ReactNode } from 'react';
import { toolbarToggle } from '../../lib/controls';

interface PillProps {
  pressed: boolean;
  onClick: () => void;
  children: ReactNode;
}

export function Pill({ pressed, onClick, children }: Readonly<PillProps>) {
  return (
    <button type="button" aria-pressed={pressed} onClick={onClick} className={`${toolbarToggle(pressed)} !h-7 !gap-1.5 !px-2.5 !text-[11px]`}>
      {children}
    </button>
  );
}
