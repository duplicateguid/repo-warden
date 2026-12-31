/**
 * What the finding filter offers, shared by each skin's presenter: every kind
 * found, plus the chosen one even once it has emptied.
 */
import type { InstructionFindingKind } from '../../api/client';
import type { InstructionKindFilterProps } from '../../views/familiars/useInstructions';
import { INSTRUCTION_KINDS, KIND_META } from './kindMeta';

export const KIND_FILTER_LABEL = 'Filter by finding';
const ALL_LABEL = 'All';

export interface KindFilterOption {
  /** Null for the option that shows every kind. */
  kind: InstructionFindingKind | null;
  label: string;
  count: number;
  pressed: boolean;
  /** Chooses the option; choosing the chosen kind again releases it. */
  choose: () => void;
}

export function kindFilterOptions({ findings, selected, onSelect }: Readonly<InstructionKindFilterProps>): KindFilterOption[] {
  const count = (kind: InstructionFindingKind) => findings.filter((finding) => finding.kind === kind).length;
  const all: KindFilterOption = {
    kind: null,
    label: ALL_LABEL,
    count: findings.length,
    pressed: selected === null,
    choose: () => onSelect(null),
  };
  const kinds = INSTRUCTION_KINDS.filter((kind) => count(kind) > 0 || kind === selected).map((kind) => ({
    kind,
    label: KIND_META[kind].label,
    count: count(kind),
    pressed: selected === kind,
    choose: () => onSelect(selected === kind ? null : kind),
  }));
  return [all, ...kinds];
}
