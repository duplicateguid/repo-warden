/** How each kind of instruction finding is worded and coloured. */
import type { InstructionFindingKind } from '../../api/client';

/** Every kind, in the order the filter offers them. */
export const INSTRUCTION_KINDS = ['missing', 'wrong_tool', 'broken', 'drift', 'weight', 'risk'] as const satisfies ReadonlyArray<InstructionFindingKind>;

export interface KindMeta {
  label: string;
  /** Theme variable of the glyph. Skins remap it to an ink on parchment. */
  colorVar: string;
}

export const KIND_META: Record<InstructionFindingKind, KindMeta> = {
  missing: { label: 'Missing', colorVar: '--arc-accent-gold' },
  wrong_tool: { label: 'Wrong tool', colorVar: '--arc-accent-purple' },
  broken: { label: 'Broken', colorVar: '--arc-accent-red' },
  drift: { label: 'Drift', colorVar: '--arc-accent-orange' },
  weight: { label: 'Weight', colorVar: '--arc-accent-cyan' },
  risk: { label: 'Risk', colorVar: '--arc-accent-red' },
};
