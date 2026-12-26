import type { HTMLAttributes, ReactNode, Ref } from 'react';
import { cn } from '@loom/utils';
import { Surface } from './Surface';
import {
  archContent,
  CARD_FONT,
  FRAME_INK,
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
    numeral?: string;
    numeralClassName?: string;
    /** Replaces the left numeral, e.g. a drag handle. */
    corner?: ReactNode;
    /** Sits between the numerals. */
    mark?: ReactNode;
  };

const CORNERS = ['top-1 left-1', 'top-1 right-1 rotate-90', 'bottom-1 right-1 rotate-180', 'bottom-1 left-1 -rotate-90'];

/** The four printed corner ornaments of the frame. */
function FrameCorners() {
  return (
    <>
      {CORNERS.map((position) => (
        <svg key={position} aria-hidden="true" data-testid="frame-corner" viewBox="0 0 30 30" fill="none" stroke="currentColor" strokeWidth={1.3} className={`pointer-events-none absolute h-6 w-6 text-[var(--arc-text-primary)]/80 ${position}`}>
          <path d="M2 28V10a8 8 0 0 1 8-8h18" />
          <path d="M6 24V12a6 6 0 0 1 6-6h12" />
          <circle cx="12.5" cy="12.5" r="1.4" fill="currentColor" stroke="none" />
        </svg>
      ))}
    </>
  );
}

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

function Arch({ art, sigil }: Readonly<Pick<FaceProps, 'art' | 'sigil'>>) {
  const content = archContent(art, sigil, 'h-[6.5rem] w-[6.5rem]');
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
    <div className={`relative flex h-full flex-col items-center gap-2 rounded-sm border-2 ${FRAME_INK} px-3 pt-3 pb-3 text-center outline outline-1 -outline-offset-[6px] outline-[var(--arc-text-primary)]/50`}>
      <FrameCorners />
      <NumeralRow numeral={props.numeral} numeralClassName={props.numeralClassName} corner={props.corner} mark={props.mark} />
      <Arch art={props.art} sigil={props.sigil} />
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
function PanelFace({ name, nameTitle, kind, caption, corner, mark, art, children }: Readonly<FaceProps>) {
  return (
    <>
      <div className="flex items-center gap-2">
        {corner}
        <h3 className="min-w-0 flex-1 truncate text-sm font-semibold text-[var(--arc-text-primary)]" title={nameTitle}>{name}</h3>
        {mark}
      </div>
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
  art,
  numeral,
  numeralClassName,
  corner,
  mark,
  children,
  ...rest
}: Readonly<EntityCardProps>) {
  const onPaper = usePaper(paper);
  const face: FaceProps = { name, nameTitle, kind, caption, sigil, art, numeral, numeralClassName, corner, mark, children };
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
