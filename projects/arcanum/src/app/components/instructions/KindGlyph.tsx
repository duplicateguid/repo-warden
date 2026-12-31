import type { ReactElement } from 'react';
import { cn } from '@loom/utils';
import type { InstructionFindingKind } from '../../api/client';
import { KIND_META } from './kindMeta';

const SIZE = 11;
const SOLID = { fill: 'currentColor' } as const;
const OUTLINE = { fill: 'none', stroke: 'currentColor', strokeWidth: 2 } as const;

const SHAPES: Record<InstructionFindingKind, ReactElement> = {
  missing: <circle cx={5.5} cy={5.5} r={4.5} strokeDasharray="2.7 2" {...OUTLINE} />,
  wrong_tool: <path d="M0 3.5h7M5 1l2.5 2.5L5 6M11 8H4M6 5.5L3.5 8 6 10.5" {...OUTLINE} strokeWidth={1.4} />,
  broken: <path d="M1.5 1.5l8 8M9.5 1.5l-8 8" {...OUTLINE} />,
  drift: <path d="M0 3.5q2.75-3 5.5 0t5.5 0M0 8.5q2.75-3 5.5 0t5.5 0" {...OUTLINE} strokeWidth={1.4} />,
  weight: <polygon points="3,1 8,1 11,11 0,11" {...SOLID} />,
  risk: <polygon points="5.5,0 11,11 0,11" {...SOLID} />,
};

/**
 * The shape and colour of a finding's kind, named for assistive technology by
 * the kind's label. Show the label beside it: colour is never the only signal.
 */
export function KindGlyph({ kind, className }: Readonly<{ kind: InstructionFindingKind; className?: string }>) {
  const { label, colorVar } = KIND_META[kind];
  return (
    <svg
      role="img"
      aria-label={label}
      data-kind={kind}
      width={SIZE}
      height={SIZE}
      viewBox={`0 0 ${SIZE} ${SIZE}`}
      className={cn('shrink-0', className)}
      style={{ color: `var(${colorVar})` }}
    >
      {SHAPES[kind]}
    </svg>
  );
}
