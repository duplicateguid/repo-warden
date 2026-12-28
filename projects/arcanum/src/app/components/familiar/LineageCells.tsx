/**
 * What lineage adds to a row's name cell: connector lines and a collapse button
 * before it, the state below it after it, and the line naming who started it.
 *
 * The guides' reach over the cell's padding is set in the skin stylesheets.
 */
import { ChevronDown, ChevronRight } from 'lucide-react';
import type { MouseEvent } from 'react';
import type { Guide, TreeRow } from './lineage';
import { StateGlyph } from './StateGlyph';
import { STATE_META } from './stateMeta';

export const LINEAGE_TEXT = {
  collapse: 'Collapse',
  expand: 'Expand',
  startedBy: 'started by',
  subagentOf: 'subagent of',
  subagentWorktree: 'Subagent worktree',
  parentIn: 'parent in',
  noRepo: 'no repository',
  faded: 'Does not match the filters.',
  under: 'Under',
  startedByGroup: 'Started by',
  attention: 'The most urgent state of the rows under this one',
} as const;

const LINE = 'absolute border-[var(--arc-border)]';

/**
 * The width of a connector column and of the collapse button, narrower where the
 * name cell is short of room. They share it, so that a row without a button
 * starts level with its parent's name.
 */
const STEP_WIDTH = 'w-[22px] @max-[16.5rem]/name:w-[16px]';
const LINE_LEFT = 'left-[9px] @max-[16.5rem]/name:left-[7px]';

/** One connector column, its lines reaching the rows above and below. */
function TreeGuide({ kind }: Readonly<{ kind: Guide }>) {
  return (
    <span aria-hidden="true" data-guide={kind} className={`arc-tree-guide relative block ${STEP_WIDTH} shrink-0 self-stretch`}>
      <span className="absolute inset-x-0">
        {kind !== 'blank' && <span className={`${LINE} ${LINE_LEFT} top-0 border-l-[1.5px] ${kind === 'elbow' ? 'h-1/2' : 'h-full'}`} />}
        {(kind === 'tee' || kind === 'elbow') && <span className={`${LINE} ${LINE_LEFT} right-px top-1/2 border-t-[1.5px]`} />}
      </span>
    </span>
  );
}

interface TreeLeadProps {
  node: TreeRow;
  name: string;
  /** The row it is under, said to assistive technology in place of the lines. */
  parentName?: string;
  onToggle: () => void;
}

function CollapseButton({ node, name, onToggle }: Readonly<Omit<TreeLeadProps, 'parentName'>>) {
  const Icon = node.collapsed ? ChevronRight : ChevronDown;
  return (
    <button
      type="button"
      onClick={onToggle}
      aria-expanded={!node.collapsed}
      aria-label={`${node.collapsed ? LINEAGE_TEXT.expand : LINEAGE_TEXT.collapse} ${name}`}
      className={`inline-flex h-[22px] ${STEP_WIDTH} shrink-0 items-center justify-center rounded-[5px] border border-[var(--arc-border)] text-[var(--arc-text-secondary)] hover:bg-[var(--arc-bg-hover)]`}
    >
      <Icon aria-hidden="true" className="h-3.5 w-3.5" />
    </button>
  );
}

/** Before the name: the connector lines and, on a parent, the collapse button. */
export function TreeLead({ node, name, parentName, onToggle }: Readonly<TreeLeadProps>) {
  if (node.guides.length === 0 && !node.collapsible) return null;
  return (
    <span className="-mr-1 flex shrink-0 items-center self-stretch">
      {node.guides.map((kind, level) => (
        // The columns are positional and never reorder.
        <TreeGuide key={level} kind={kind} />
      ))}
      {node.collapsible && <CollapseButton node={node} name={name} onToggle={onToggle} />}
      {node.dimmed && <span className="sr-only">{LINEAGE_TEXT.faded}</span>}
      {parentName && (
        <span className="sr-only">
          {LINEAGE_TEXT.under} {parentName}.
        </span>
      )}
    </span>
  );
}

/** `1 needs you`, `2 need you`, `1 at risk`. */
function attentionWords(state: keyof typeof STATE_META, count: number): string {
  const label = STATE_META[state].label.toLowerCase();
  return `${count} ${state === 'needs-you' && count > 1 ? 'need you' : label}`;
}

/** After the name: the most urgent state below the row, and what a collapse hid. */
export function TreeTrail({ node }: Readonly<{ node: TreeRow }>) {
  const { attention, hidden } = node;
  if (!attention) return null;
  return (
    <>
      <span
        title={LINEAGE_TEXT.attention}
        className="inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full border px-2 py-px text-[11px] font-normal text-[var(--arc-text-primary)]"
        style={{ borderColor: `color-mix(in srgb, var(${STATE_META[attention.state].colorVar}) 70%, transparent)` }}
      >
        {/* The words beside it already name the state. */}
        <span aria-hidden="true" className="flex">
          <StateGlyph state={attention.state} />
        </span>
        {attentionWords(attention.state, attention.count)}
      </span>
      {hidden > 0 && <span className="shrink-0 whitespace-nowrap text-[11px] font-normal text-[var(--arc-text-muted)]">{hidden} hidden</span>}
    </>
  );
}

interface ParentNoteProps {
  relation: string;
  name: string;
  /** Goes to the parent's row; left out when that row is not shown. */
  onShow?: () => void;
}

/** Follows the link without changing the address, which the router reads. */
const jump = (onShow: () => void) => (event: MouseEvent) => {
  event.preventDefault();
  onShow();
};

/** `started by <parent>`, the parent a link to its row when the row is shown. */
export function ParentNote({ relation, name, onShow }: Readonly<ParentNoteProps>) {
  return (
    <>
      {relation}{' '}
      {onShow ? (
        // An anchor rather than a button, so a long name truncates inside its line.
        <a href="#familiar" onClick={jump(onShow)} className="text-[var(--arc-accent-cyan)] underline underline-offset-2">
          {name}
        </a>
      ) : (
        name
      )}
    </>
  );
}
