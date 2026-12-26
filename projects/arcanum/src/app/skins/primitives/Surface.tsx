import { createContext, useContext, type HTMLAttributes, type ReactNode } from 'react';
import { cn } from '@loom/utils';
import { FRAME_INK, usePaper } from './cardParts';

export type SurfaceProps = HTMLAttributes<HTMLElement> & {
  /** Element to render; a `section` with an `aria-label` is a landmark. */
  as?: 'section' | 'div';
};

const OpenContext = createContext(false);

/**
 * Draws the panels inside it open on a paper skin: no ground and no frame, only
 * a rule between neighbours. For a page of many small blocks, such as Settings,
 * where a frame around each one is clutter.
 */
export function OpenSurfaces({ children }: Readonly<{ children: ReactNode }>) {
  return <OpenContext.Provider value>{children}</OpenContext.Provider>;
}

/**
 * The single printed rule inset in a panel on paper. It is the first child and
 * has no margin, so a panel's child spacing is unchanged.
 */
function PaperFrame() {
  return (
    <span
      aria-hidden="true"
      data-testid="surface-frame"
      className={`arc-frame pointer-events-none absolute inset-[3px] !m-0 rounded-sm border ${FRAME_INK}`}
    />
  );
}

/** A panel. Its look comes from the active skin's rules; on paper it is framed, or open inside {@link OpenSurfaces}. */
export function Surface({ as: Element = 'section', className, children, ...props }: Readonly<SurfaceProps>) {
  const onPaper = usePaper(undefined);
  const open = useContext(OpenContext) && onPaper;
  const framed = onPaper && !open;
  return (
    <Element className={cn(open ? 'arc-block' : 'arc-surface', framed && 'relative', className)} {...props}>
      {framed && <PaperFrame />}
      {children}
    </Element>
  );
}
