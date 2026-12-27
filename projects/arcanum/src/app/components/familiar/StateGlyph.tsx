import type { ReactElement } from 'react';
import { cn } from '@loom/utils';
import type { WorktreeState } from '../../api/client';
import { STATE_META } from './stateMeta';

/** Width and height of every shape, in pixels. */
export const GLYPH_SIZE = 11;

const SOLID = { fill: 'currentColor' } as const;
const OUTLINE = { fill: 'none', stroke: 'currentColor', strokeWidth: 2 } as const;
const ROUND = { cx: 5.5, cy: 5.5 } as const;

const SHAPES: Record<WorktreeState, ReactElement> = {
  'needs-you': <polygon points="5.5,0 11,5.5 5.5,11 0,5.5" {...SOLID} />,
  active: <circle {...ROUND} r={5.5} {...SOLID} />,
  resting: <circle {...ROUND} r={4.5} {...OUTLINE} />,
  'at-risk': <polygon points="5.5,0 11,11 0,11" {...SOLID} />,
  parked: <rect x={1} y={1} width={9} height={9} {...OUTLINE} />,
  landed: <rect width={11} height={11} rx={2} {...SOLID} />,
  orphaned: <circle {...ROUND} r={4.5} strokeDasharray="2.7 2" {...OUTLINE} />,
};

/**
 * The shape and colour of a worktree state, named for assistive technology by
 * the state's label. The colour follows the theme, and is an ink on parchment.
 */
export function StateGlyph({ state, className }: Readonly<{ state: WorktreeState; className?: string }>) {
  const { label, colorVar } = STATE_META[state];
  return (
    <svg
      role="img"
      aria-label={label}
      data-state={state}
      width={GLYPH_SIZE}
      height={GLYPH_SIZE}
      viewBox={`0 0 ${GLYPH_SIZE} ${GLYPH_SIZE}`}
      className={cn('shrink-0', className)}
      style={{ color: `var(${colorVar})` }}
    >
      {SHAPES[state]}
    </svg>
  );
}

/**
 * The glyph in a box the skin can move: a ring around the one that waits for
 * the user, a fade on the busy one. Other states stand still.
 */
export function LiveStateGlyph({ state, className }: Readonly<{ state: WorktreeState; className?: string }>) {
  return (
    <span className={cn('arc-state-motion relative w-max', className)} data-state={state} style={{ color: `var(${STATE_META[state].colorVar})` }}>
      <StateGlyph state={state} className="block" />
    </span>
  );
}
