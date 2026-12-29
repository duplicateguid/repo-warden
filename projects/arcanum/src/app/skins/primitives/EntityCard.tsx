import type { HTMLAttributes, ReactNode, Ref } from 'react';
import { cn } from '@loom/utils';
import { Surface } from './Surface';
import {
  archContent,
  CARD_FONT,
  FRAME_INK,
  FrameCorners,
  KindLine,
  paperClassName,
  usePaper,
  type CardContent,
  type CardLook,
} from './cardParts';

export type EntityCardProps = Omit<HTMLAttributes<HTMLDivElement>, 'title'> &
  CardContent &
  CardLook & {
    ref?: Ref<HTMLDivElement>;
    /** Printed in both top corners on paper; not shown on a panel. */
    numeral?: ReactNode;
    numeralClassName?: string;
    /** Replaces the left numeral, e.g. a drag handle. */
    corner?: ReactNode;
    /** Sits between the numerals. */
    mark?: ReactNode;
    /** Follows the arch, above the name, e.g. a warning band. */
    banner?: ReactNode;
    /** Classes of the printed frame, e.g. another colour; not used on a panel. */
    frameClassName?: string;
  };

type FaceProps = Omit<EntityCardProps, keyof CardLook | 'className' | 'ref' | 'underlay' | 'overlay'>;

function NumeralRow({ numeral, numeralClassName, corner, mark }: Readonly<Pick<FaceProps, 'numeral' | 'numeralClassName' | 'corner' | 'mark'>>) {
  if (numeral === undefined && !corner && !mark) return null;
  return (
    <div className={cn('flex w-full items-center justify-between', CARD_FONT, 'text-[13px] leading-none', numeralClassName ?? 'text-[var(--arc-text-muted)]')}>
      {corner ?? <span>{numeral}</span>}
      {mark ?? <span />}
      <span>{numeral}</span>
    </div>
  );
}

function Arch({ art, sigil, sigilClassName }: Readonly<Pick<FaceProps, 'art' | 'sigil' | 'sigilClassName'>>) {
  const content = archContent(art, sigil, 'h-[6.5rem] w-[6.5rem]', sigilClassName);
  if (!content) return null;
  return (
    <div data-testid="sigil-arch" className="arc-arch grid h-[9.25rem] w-[8.75rem] shrink-0 place-items-center text-[var(--arc-text-primary)]">
      {content}
    </div>
  );
}

/** The printed frame of a tall card. */
function PaperFace({ name, nameTitle, kind, caption, children, ...props }: Readonly<FaceProps>) {
  return (
    <div className={cn('relative flex h-full flex-col items-center gap-2 rounded-sm border-2 px-3 pt-3 pb-3 text-center outline outline-1 -outline-offset-[6px] outline-[var(--arc-text-primary)]/50', FRAME_INK, props.frameClassName)}>
      <FrameCorners />
      <NumeralRow numeral={props.numeral} numeralClassName={props.numeralClassName} corner={props.corner} mark={props.mark} />
      <Arch art={props.art} sigil={props.sigil} sigilClassName={props.sigilClassName} />
      {props.banner}
      <div className={`flex w-full flex-col items-center gap-1 ${CARD_FONT} text-[length:var(--arc-card-font-size)]`}>
        <h3 className="w-full truncate text-[1em] font-semibold tracking-wide text-[var(--arc-text-primary)]" title={nameTitle}>{name}</h3>
        {caption ?? <KindLine kind={kind} />}
      </div>
      {children && <div className={`h-px w-3/5 border-t ${FRAME_INK}`} />}
      {children}
    </div>
  );
}

/** The same content on a plain panel: no frame, numerals or sigil. */
function PanelFace({ name, nameTitle, kind, caption, corner, mark, art, banner, children }: Readonly<FaceProps>) {
  return (
    <>
      <div className="flex items-center gap-2">
        {corner}
        <h3 className="min-w-0 flex-1 truncate text-sm font-semibold text-[var(--arc-text-primary)]" title={nameTitle}>{name}</h3>
        {mark}
      </div>
      {banner}
      {caption ?? <KindLine kind={kind} />}
      {art}
      {children}
    </>
  );
}

/**
 * A tall card for one thing: a repository, a cluster, a node. On paper it is a
 * framed card with numerals and an arch; otherwise it is a bordered panel. Extra
 * props (`data-*`, `style`, handlers) reach the outer element.
 */
export function EntityCard({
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
  numeral,
  numeralClassName,
  corner,
  mark,
  banner,
  frameClassName,
  children,
  ...rest
}: Readonly<EntityCardProps>) {
  const onPaper = usePaper(paper);
  const face: FaceProps = { name, nameTitle, kind, caption, sigil, sigilClassName, art, numeral, numeralClassName, corner, mark, banner, frameClassName, children };
  const shared = { ...rest, ref, 'data-tone': tone };
  if (!onPaper) {
    return (
      <Surface as="div" {...shared} className={cn('arc-entity relative flex h-full flex-col gap-2', interactive && 'cursor-pointer', className)}>
        {underlay}
        <PanelFace {...face} />
        {overlay}
      </Surface>
    );
  }
  return (
    <div
      {...shared}
      className={cn('arc-entity group relative h-full min-h-[23rem] rounded-lg p-1.5 text-[var(--arc-text-primary)]', paperClassName(interactive), className)}
    >
      {underlay}
      <PaperFace {...face} />
      {overlay}
    </div>
  );
}
