/** The Ledger finding filter: a pill per kind, with its glyph and count. */
import { KindGlyph } from '../../components/instructions/KindGlyph';
import { KIND_FILTER_LABEL, kindFilterOptions } from '../../components/instructions/kindFilterOptions';
import { Pill } from '../../components/familiar/Pill';
import type { InstructionKindFilterProps } from '../../views/familiars/useInstructions';

export function InstructionKindFilter(props: Readonly<InstructionKindFilterProps>) {
  return (
    <div role="group" aria-label={KIND_FILTER_LABEL} className="flex flex-wrap items-center gap-1">
      {kindFilterOptions(props).map(({ kind, label, count, disabled, pressed, choose }) => (
        <Pill key={label} pressed={pressed} onClick={choose} disabled={disabled}>
          {/* The label beside it already names the kind. */}
          {kind && (
            <span aria-hidden="true" className="flex">
              <KindGlyph kind={kind} />
            </span>
          )}
          {label} {count}
        </Pill>
      ))}
    </div>
  );
}
