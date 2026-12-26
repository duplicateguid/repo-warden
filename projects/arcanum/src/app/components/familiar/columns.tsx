/**
 * The columns of the two worktree tables (Familiars, and a repository's
 * worktrees), for `DataTable` and `GroupedDataTable`. One builder keeps their
 * order and sizing the same; a table only says what each cell reads.
 *
 * Only the name column grows. Every other column is as wide as its content, and
 * the table scrolls sideways before any of them gives up width.
 *
 * The `arc-wt-glyph` and `arc-wt-lines` classes are styled in the skin
 * stylesheets, beside the table rules.
 */
import type { ReactNode } from 'react';
import type { PRRef, WorktreeState } from '../../api/client';
import type { DataColumn } from '../../skins/primitives/DataTable';
import { StateGlyph } from './StateGlyph';
import { formatInState, NO_VALUE, STATE_META } from './stateMeta';

export interface AheadBehind {
  ahead: number;
  behind: number;
}

export interface WorktreeColumnsSpec<Row> {
  /** Undefined for a row without a state, such as an idle main checkout. */
  state: (row: Row) => WorktreeState | undefined;
  /** The growing name column: a main line and an optional line under it. */
  name: {
    header: string;
    primary: (row: Row) => string;
    secondary?: (row: Row) => string | undefined;
    /** Commits ahead of and behind the upstream, shown after the main line unless both are zero. */
    aheadBehind?: (row: Row) => AheadBehind | undefined;
    /** A control before the two lines, such as a selection checkbox. */
    leading?: (row: Row) => ReactNode;
  };
  /** The one-line column after the name: repository, or who made the worktree. */
  owner: { header: string; value: (row: Row) => string | undefined };
  /** The line under the state's label. */
  stateDetail: (row: Row) => string | undefined;
  /** RFC 3339 time the row entered its state. */
  since: (row: Row) => string | undefined;
  /** Narrower minimums for the name and state columns, for a table in less room. */
  compact?: boolean;
  pr: (row: Row) => PRRef | undefined;
  /**
   * The row's buttons, at most 28px high. The column is as wide as the widest
   * row's buttons.
   */
  actions: (row: Row) => ReactNode;
  /** The clock of the "in state" column; defaults to `Date.now`. */
  now?: () => number;
}

const hidden = (text: string) => <span className="sr-only">{text}</span>;

const WIDTHS = {
  roomy: { name: 'min-w-[14rem]', state: 'max-w-[16rem] min-w-[10rem]' },
  compact: { name: 'min-w-[8rem]', state: 'max-w-[11rem] min-w-[8rem]' },
} as const;

const widthsFor = ({ compact }: { compact?: boolean }) => (compact ? WIDTHS.compact : WIDTHS.roomy);

/** Truncates a line at its start, keeping the end of a path or branch in view. */
const KEEP_END = 'text-left [direction:rtl]';

/** A line that keeps its height when empty, so every row is as tall as the rest. */
function Line({ text, className, keepEnd }: Readonly<{ text: string | undefined; className: string; keepEnd?: boolean }>) {
  const content = text || '\u00a0';
  return (
    <span className={`block truncate ${className}${keepEnd ? ` ${KEEP_END}` : ''}`}>
      {/* Isolated, so the right-to-left box does not move a leading "/" to the end. */}
      {keepEnd ? <bdi dir="ltr">{content}</bdi> : content}
    </span>
  );
}

/** `↑4 ↓2`, named in words; nothing when level with the upstream. */
function Counts({ value }: Readonly<{ value: AheadBehind | undefined }>) {
  if (!value || (value.ahead === 0 && value.behind === 0)) return null;
  const words = `${value.ahead} ahead, ${value.behind} behind`;
  return (
    <span role="img" aria-label={words} title={words} className="shrink-0 whitespace-nowrap text-[11.5px] font-normal tabular-nums text-[var(--arc-text-muted)]">
      ↑{value.ahead} ↓{value.behind}
    </span>
  );
}

interface TwoLinesProps {
  primary: string;
  secondary?: string;
  leading?: ReactNode;
  /** Follows the main line, which truncates before this gives up any width. */
  trailing?: ReactNode;
  keepSecondaryEnd?: boolean;
}

function TwoLines({ primary, secondary, leading, trailing, keepSecondaryEnd }: Readonly<TwoLinesProps>) {
  return (
    <span className="arc-wt-lines flex min-w-0 items-center gap-2">
      {leading}
      <span className="block min-w-0 flex-1">
        <span className="flex items-baseline gap-1.5">
          <Line text={primary} className="min-w-0 leading-5 font-semibold" />
          {trailing}
        </span>
        <Line text={secondary} keepEnd={keepSecondaryEnd} className="leading-4 text-[11.5px] font-normal text-[var(--arc-text-muted)]" />
      </span>
    </span>
  );
}

const fullText = (...lines: Array<string | undefined>) => lines.filter(Boolean).join('\n') || undefined;

function glyphColumn<Row>({ state }: WorktreeColumnsSpec<Row>): DataColumn<Row> {
  return {
    id: 'glyph',
    header: <span className="arc-wt-glyph block w-[28px]">{hidden('Status icon')}</span>,
    title: (row) => {
      const value = state(row);
      return value && STATE_META[value].label;
    },
    cell: (row) => {
      const value = state(row);
      return <span className="arc-wt-glyph block w-[28px]">{value && <StateGlyph state={value} className="mx-auto block" />}</span>;
    },
  };
}

function nameColumn<Row>(spec: WorktreeColumnsSpec<Row>): DataColumn<Row> {
  const { name } = spec;
  return {
    id: 'name',
    // The growing cell has no minimum width of its own, so its heading sets the column's.
    header: <span className={`block ${widthsFor(spec).name}`}>{name.header}</span>,
    grow: true,
    title: (row) => fullText(name.primary(row), name.secondary?.(row)),
    cell: (row) => (
      <TwoLines
        primary={name.primary(row)}
        secondary={name.secondary?.(row)}
        leading={name.leading?.(row)}
        trailing={<Counts value={name.aheadBehind?.(row)} />}
        keepSecondaryEnd
      />
    ),
  };
}

function ownerColumn<Row>({ owner }: WorktreeColumnsSpec<Row>): DataColumn<Row> {
  return {
    id: 'owner',
    header: owner.header,
    title: (row) => owner.value(row),
    cell: (row) => <span className="block max-w-[12rem] truncate">{owner.value(row) || NO_VALUE}</span>,
  };
}

function stateColumn<Row>(spec: WorktreeColumnsSpec<Row>): DataColumn<Row> {
  const { state, stateDetail } = spec;
  const label = (row: Row) => {
    const value = state(row);
    return value ? STATE_META[value].label : NO_VALUE;
  };
  return {
    id: 'state',
    header: 'State',
    title: (row) => fullText(label(row), stateDetail(row)),
    cell: (row) => (
      <span className={`block ${widthsFor(spec).state}`}>
        <TwoLines primary={label(row)} secondary={stateDetail(row)} />
      </span>
    ),
  };
}

function inStateColumn<Row>({ since, now }: WorktreeColumnsSpec<Row>): DataColumn<Row> {
  return {
    id: 'since',
    header: 'In state',
    numeric: true,
    title: (row) => {
      const value = since(row);
      return value && `Since ${new Date(value).toLocaleString()}`;
    },
    cell: (row) => <span className="whitespace-nowrap tabular-nums">{formatInState(since(row), now?.())}</span>,
  };
}

/** `Pull request #12, open draft`. */
function describePR({ number, state, isDraft }: PRRef): string {
  const draft = isDraft ? ' draft' : '';
  return `Pull request #${number}, ${state.toLowerCase()}${draft}`;
}

function prColumn<Row>({ pr }: WorktreeColumnsSpec<Row>): DataColumn<Row> {
  return {
    id: 'pr',
    header: 'PR',
    title: (row) => {
      const value = pr(row);
      return value && describePR(value);
    },
    cell: (row) => {
      const value = pr(row);
      if (!value) return <span>{NO_VALUE}</span>;
      return (
        <a href={value.url} target="_blank" rel="noopener noreferrer" aria-label={describePR(value)} className="whitespace-nowrap hover:underline">
          #{value.number}
        </a>
      );
    },
  };
}

function actionsColumn<Row>({ actions }: WorktreeColumnsSpec<Row>): DataColumn<Row> {
  return {
    id: 'actions',
    header: hidden('Actions'),
    cell: (row) => <div className="ml-auto flex w-max flex-nowrap items-center justify-end gap-1.5 whitespace-nowrap">{actions(row)}</div>,
  };
}

/**
 * The columns in their fixed order: glyph, name, owner, state, in state, PR,
 * actions.
 */
export function worktreeColumns<Row>(spec: WorktreeColumnsSpec<Row>): DataColumn<Row>[] {
  return [
    glyphColumn(spec),
    nameColumn(spec),
    ownerColumn(spec),
    stateColumn(spec),
    inStateColumn(spec),
    prColumn(spec),
    actionsColumn(spec),
  ];
}
