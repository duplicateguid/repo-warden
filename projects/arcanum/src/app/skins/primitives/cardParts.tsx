/** What {@link EntityCard} and {@link Slip} share. */
import type { ReactNode } from 'react';
import { cn } from '@loom/utils';
import { RepoSigil } from '../../components/RepoSigil';
import { useSkin } from '../useSkin';

/** `danger` draws a red rim, for a group whose members can do harm. */
export type CardTone = 'default' | 'danger';

export interface CardLook {
  tone?: CardTone;
  /** A card that reacts to the pointer and keyboard focus: hover glow on paper. */
  interactive?: boolean;
  /** Draw on paper whatever the skin does; defaults to the skin's ground. */
  paper?: boolean;
}

export interface CardContent {
  name: string;
  /** Hover text of the name. */
  nameTitle?: string;
  /** What this is, e.g. "Node"; plain uppercase text under the name. */
  kind?: string;
  /** Replaces the kind line with custom content. */
  caption?: ReactNode;
  /** Name whose sigil is drawn on paper when there is no `art`. */
  sigil?: string;
  /** Content of the arch, e.g. a chart; shown under every skin. */
  art?: ReactNode;
  /** Rendered before the card's content, e.g. a full-card button. */
  underlay?: ReactNode;
  /** Rendered after the card's content, e.g. a decorative effect. */
  overlay?: ReactNode;
}

// The frame is drawn in the paper's ink (skins/tarot.css remaps the tokens inside .arc-paper).
export const FRAME_INK = 'border-[var(--arc-text-primary)]/80';
// No synthesised bold: a single-weight face such as IM Fell English smears when faked.
export const CARD_FONT = 'font-[family-name:var(--arc-card-font)] [font-synthesis-weight:none]';

/** Whether a card is paper here: forced by the caller, else the skin's ground. */
export function usePaper(paper: boolean | undefined): boolean {
  const skin = useSkin();
  return paper ?? skin.paperGround;
}

/** The paper face classes of an interactive or still card. */
export function paperClassName(interactive: boolean | undefined): string {
  return cn(
    'arc-paper',
    interactive &&
      'arc-paper-card cursor-pointer transition-[border-color,box-shadow] duration-[var(--arc-duration-base)] ease-[var(--arc-ease-out)]',
  );
}

export function KindLine({ kind }: Readonly<{ kind?: string }>) {
  if (!kind) return null;
  return (
    <p className="w-full truncate font-[family-name:var(--arc-ui-font)] text-[11px] uppercase leading-tight tracking-wider text-[var(--arc-text-muted)]">
      {kind}
    </p>
  );
}

/** The arch content on paper: `art`, else the sigil of `sigil`, else nothing. */
export function archContent(art: ReactNode, sigil: string | undefined, sigilSize: string): ReactNode {
  if (art) return art;
  if (!sigil) return null;
  return <RepoSigil name={sigil} className={cn('text-[var(--arc-accent-gold)]', sigilSize)} />;
}
