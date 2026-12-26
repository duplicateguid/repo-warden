import type { HTMLAttributes } from 'react';
import { cn } from '@loom/utils';
import { FRAME_INK, FrameCorners, usePaper } from './cardParts';

export type SurfaceProps = HTMLAttributes<HTMLElement> & {
  /** Element to render; a `section` with an `aria-label` is a landmark. */
  as?: 'section' | 'div';
};

/**
 * The printed double rule and corner ornaments, inset in a panel on paper. It is
 * the first child and has no margin, so a panel's child spacing is unchanged.
 */
function PaperFrame() {
  return (
    <span
      aria-hidden="true"
      data-testid="surface-frame"
      className={`pointer-events-none absolute inset-[3px] !m-0 rounded-sm border-2 ${FRAME_INK} outline outline-1 -outline-offset-[5px] outline-[var(--arc-text-primary)]/50`}
    >
      <FrameCorners size="h-3 w-3" />
    </span>
  );
}

/** A panel. Its look comes from the active skin's `.arc-surface` rules; on paper it is framed. */
export function Surface({ as: Element = 'section', className, children, ...props }: Readonly<SurfaceProps>) {
  const onPaper = usePaper(undefined);
  return (
    <Element className={cn('arc-surface', onPaper && 'relative', className)} {...props}>
      {onPaper && <PaperFrame />}
      {children}
    </Element>
  );
}
