import type { HTMLAttributes, ReactNode, Ref } from 'react';
import { cn } from '@loom/utils';
import { Surface } from './Surface';
import { archContent, FRAME_INK, KindLine, paperClassName, usePaper, type CardContent, type CardLook } from './cardParts';

export type SlipProps = Omit<HTMLAttributes<HTMLDivElement>, 'title'> &
  CardContent &
  CardLook & {
    ref?: Ref<HTMLDivElement>;
    /** A line above the name, e.g. the group and scope of a cantrip. */
    eyebrow?: ReactNode;
    /** Replaces the classes of the name, e.g. to set it in the code font. */
    nameClassName?: string;
  };

const NAME = 'text-sm font-semibold';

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
  sigilClassName,
  art,
  eyebrow,
  nameClassName = NAME,
  children,
  ...rest
}: Readonly<SlipProps>) {
  const onPaper = usePaper(paper);
  const text = (
    <div className="min-w-0 flex-1 text-left">
      {eyebrow}
      <p className={cn('truncate text-[var(--arc-text-primary)]', nameClassName)} title={nameTitle}>{name}</p>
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
  const content = archContent(art, sigil, 'h-8 w-8', sigilClassName);
  return (
    <div {...shared} className={cn('arc-slip group relative rounded-lg p-1 text-[var(--arc-text-primary)]', paperClassName(interactive), className)}>
      {underlay}
      <div className={`arc-frame relative flex h-full items-center gap-3 rounded-sm border ${FRAME_INK} px-3 py-2.5`}>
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
