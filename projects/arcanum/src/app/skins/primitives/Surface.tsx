import type { HTMLAttributes } from 'react';
import { cn } from '@loom/utils';

export type SurfaceProps = HTMLAttributes<HTMLElement> & {
  /** Element to render; a `section` with an `aria-label` is a landmark. */
  as?: 'section' | 'div';
};

/** A panel. Its look comes from the active skin's `.arc-surface` rules. */
export function Surface({ as: Element = 'section', className, ...props }: Readonly<SurfaceProps>) {
  return <Element className={cn('arc-surface', className)} {...props} />;
}
