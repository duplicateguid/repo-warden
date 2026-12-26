import type { ReactNode } from 'react';
import { cn } from '@loom/utils';

export interface SurfaceHeaderProps {
  title: ReactNode;
  /** Controls shown opposite the title. */
  actions?: ReactNode;
  /** Heading level of the title. */
  level?: 2 | 3;
  className?: string;
}

/** The heading row of a {@link Surface}. */
export function SurfaceHeader({ title, actions, level = 2, className }: Readonly<SurfaceHeaderProps>) {
  const Heading = level === 2 ? 'h2' : 'h3';
  return (
    <div className={cn('arc-surface-header', className)}>
      <Heading className="arc-surface-title">{title}</Heading>
      {actions}
    </div>
  );
}
