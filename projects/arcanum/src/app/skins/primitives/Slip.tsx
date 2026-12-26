import type { HTMLAttributes, Ref } from 'react';
import { cn } from '@loom/utils';
import { Surface } from './Surface';
import { archContent, FRAME_INK, KindLine, paperClassName, usePaper, type CardContent, type CardLook } from './cardParts';

export type SlipProps = Omit<HTMLAttributes<HTMLDivElement>, 'title'> &
  CardContent &
  CardLook & { ref?: Ref<HTMLDivElement> };

/**
 * A small landscape card for one of many things: an application, a cantrip.
 * A small arch, the name and kind, then `children` at the right. Off paper it is
 * a bordered panel.
 */
export function Slip({
  ref,
  className,
  tone = 'default',
  interactive,
  paper,
  underlay,
  overlay,
  name,
  nameTitle,
  kind,
  caption,
  sigil,
  art,
  children,
  ...rest
}: Readonly<SlipProps>) {
  const onPaper = usePaper(paper);
  const text = (
    <div className="min-w-0 flex-1 text-left">
      <p className="truncate text-sm font-semibold text-[var(--arc-text-primary)]" title={nameTitle}>{name}</p>
      {caption ?? <KindLine kind={kind} />}
    </div>
  );
  const shared = { ...rest, ref, 'data-tone': tone };
  if (!onPaper) {
    return (
      <Surface as="div" {...shared} className={cn('arc-slip relative flex items-center gap-2 p-2', interactive && 'cursor-pointer', className)}>
        {underlay}
        {art}
        {text}
        {children}
        {overlay}
      </Surface>
    );
  }
  const content = archContent(art, sigil, 'h-8 w-8');
  return (
    <div {...shared} className={cn('arc-slip group relative rounded-lg p-1 text-[var(--arc-text-primary)]', paperClassName(interactive), className)}>
      {underlay}
      <div className={`relative flex items-center gap-2 rounded-sm border ${FRAME_INK} p-1.5`}>
        {content && (
          <div data-testid="slip-arch" className="arc-arch grid h-12 w-10 shrink-0 place-items-center text-[var(--arc-text-primary)]">
            {content}
          </div>
        )}
        {text}
        {children}
      </div>
      {overlay}
    </div>
  );
}
