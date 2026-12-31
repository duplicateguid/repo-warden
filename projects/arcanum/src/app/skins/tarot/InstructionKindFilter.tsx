/**
 * The Tarot finding filter: the parchment cards of the state filter, with the
 * kind's glyph in the arched window.
 */
import { cn } from '@loom/utils';
import { Sparkle } from 'lucide-react';
import { KindGlyph } from '../../components/instructions/KindGlyph';
import { KIND_FILTER_LABEL, kindFilterOptions, type KindFilterOption } from '../../components/instructions/kindFilterOptions';
import type { InstructionKindFilterProps } from '../../views/familiars/useInstructions';
import { paperClassName } from '../primitives/cardParts';

function KindCard({ kind, label, count, disabled, pressed, choose }: Readonly<KindFilterOption>) {
  return (
    <button
      type="button"
      onClick={choose}
      disabled={disabled}
      aria-pressed={pressed}
      aria-label={`${label} ${count}`}
      // `data-pinned` is the card finish's gilt rim (skins/tarot-cards.css).
      data-pinned={pressed || undefined}
      className={cn(paperClassName(true), 'arc-state-card flex w-[76px] shrink-0 flex-col items-center gap-0.5 rounded-md px-1 pt-1.5 pb-1 text-[var(--arc-text-primary)] disabled:opacity-35')}
    >
      <span aria-hidden="true" className="arc-arch arc-state-window flex h-8 w-[30px] items-center justify-center">
        {kind ? <KindGlyph kind={kind} /> : <Sparkle className="h-3.5 w-3.5 text-[var(--arc-accent-gold)]" />}
      </span>
      <span className="arc-state-count text-[17px] font-semibold leading-tight lining-nums tabular-nums">{count}</span>
      <span className="whitespace-nowrap text-[9px] font-semibold uppercase leading-tight tracking-[0.06em]">{label}</span>
    </button>
  );
}

export function InstructionKindFilter(props: Readonly<InstructionKindFilterProps>) {
  return (
    <div role="group" aria-label={KIND_FILTER_LABEL} className="flex flex-wrap items-end gap-2 pb-1">
      {kindFilterOptions(props).map((option) => (
        <KindCard key={option.label} {...option} />
      ))}
    </div>
  );
}
