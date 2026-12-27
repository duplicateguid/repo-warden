/** The Ledger state filter: a pill per state, with its glyph and count. */
import { Pill } from '../../components/familiar/Pill';
import { STATE_FILTER_LABEL, stateFilterOptions } from '../../components/familiar/stateFilter';
import { StateGlyph } from '../../components/familiar/StateGlyph';
import type { FamiliarStateFilterProps } from '../../views/useFamiliars';

export function FamiliarStateFilter(props: Readonly<FamiliarStateFilterProps>) {
  return (
    <div role="group" aria-label={STATE_FILTER_LABEL} className="flex flex-wrap items-center gap-1">
      {stateFilterOptions(props).map(({ state, label, count, pressed, choose }) => (
        <Pill key={label} pressed={pressed} onClick={choose}>
          {/* The label beside it already names the state. */}
          {state && (
            <span aria-hidden="true" className="flex">
              <StateGlyph state={state} />
            </span>
          )}
          {label} {count}
        </Pill>
      ))}
    </div>
  );
}
