/**
 * What the finding filter offers, shared by each skin's presenter: every kind,
 * with how many findings it has, none included.
 */
import type { InstructionFindingKind } from '../../api/client';
import type { InstructionKindFilterProps } from '../../views/familiars/useInstructions';
import { INSTRUCTION_KINDS, KIND_META } from './kindMeta';

export const KIND_FILTER_LABEL = 'Filter by finding';
const ALL_LABEL = 'All';
/** What stands for a count where nothing can be read. */
export const NO_COUNT = '–';

export interface KindFilterOption {
  /** Null for the option that shows every kind. */
  kind: InstructionFindingKind | null;
  label: string;
  count: number | typeof NO_COUNT;
  disabled: boolean;
  pressed: boolean;
  /** Chooses the option; choosing the chosen kind again releases it. */
  choose: () => void;
}

export function kindFilterOptions({ findings, selected, onSelect, unavailable = false }: Readonly<InstructionKindFilterProps>): KindFilterOption[] {
  const option = (kind: InstructionFindingKind | null, label: string, count: number): KindFilterOption => ({
    kind,
    label,
    count: unavailable ? NO_COUNT : count,
    disabled: unavailable,
    pressed: !unavailable && selected === kind,
    // Choosing the chosen kind again releases it.
    choose: () => onSelect(selected === kind ? null : kind),
  });
  return [
    option(null, ALL_LABEL, findings.length),
    ...INSTRUCTION_KINDS.map((kind) => option(kind, KIND_META[kind].label, findings.filter((finding) => finding.kind === kind).length)),
  ];
}
