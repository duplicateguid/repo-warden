/**
 * Which row started which, and the order and connector lines of the trees that
 * "Group by: Lineage" draws. Pure functions over the rows; nothing is rendered.
 */
import { WORKTREE_STATES, type Familiar, type WorktreeState } from '../../api/client';

const AGENT_PREFIX = 'agent-';
const AGENT_DIR = '/.claude/worktrees';
/** How much of a subagent worktree's id a row shows. */
const AGENT_ID_LENGTH = 6;

/** What one connector column draws beside a row. */
export type Guide = 'pass' | 'blank' | 'tee' | 'elbow';

/** The most urgent state below a row, and how many rows below are in it. */
export interface Attention {
  state: WorktreeState;
  count: number;
}

export interface TreeRow {
  row: Familiar;
  /** One per level above the row; empty for a root. */
  guides: ReadonlyArray<Guide>;
  /** Shown only as the ancestor of a matching row. */
  dimmed: boolean;
  /** Whether rows are shown under it, so it can be collapsed. */
  collapsible: boolean;
  collapsed: boolean;
  /** Matching rows the collapse took away. */
  hidden: number;
  /** Set on every row that started another, whatever the filters show. */
  attention?: Attention;
  /** Set when the row's parent is in another repository, or in none: its name, empty for none. */
  parentRepo?: string;
}

/** The rows of one parent that is not listed, and what is under them. */
export interface EndedParent {
  name: string;
  rows: ReadonlyArray<Familiar>;
  /** How many of its rows match, those a collapse hides included. */
  matches: number;
}

export interface Lineage {
  /** Every row of a tree, those under an unlisted parent included. */
  trees: ReadonlyArray<TreeRow>;
  /** The trees whose root names no parent. */
  treeCount: number;
  /** How many rows of those trees match, those a collapse hides included. */
  treeMatches: number;
  /** One per name of an unlisted parent, the most urgent first. */
  ended: ReadonlyArray<EndedParent>;
  /** Matching rows with no parent, named or listed, and no child, in the order given. */
  flat: ReadonlyArray<Familiar>;
}

const location = ({ worktree, session }: Familiar) => worktree?.path ?? session?.cwd ?? '';

/**
 * A key for each row. Rows can share an id (one session in several
 * directories), so the directory is part of it.
 */
export function familiarKeys(rows: ReadonlyArray<Familiar>): Map<Familiar, string> {
  const keys = new Map<Familiar, string>();
  const used = new Map<string, number>();
  for (const row of rows) {
    const key = `${row.id}|${location(row)}`;
    const seen = used.get(key) ?? 0;
    used.set(key, seen + 1);
    keys.set(row, seen === 0 ? key : `${key}#${seen}`);
  }
  return keys;
}

/** The short id of a subagent's worktree, or nothing for any other row. */
export function subagentId({ worktree }: Familiar): string | undefined {
  if (!worktree) return undefined;
  const cut = worktree.path.lastIndexOf('/');
  const name = worktree.path.slice(cut + 1);
  if (!name.startsWith(AGENT_PREFIX) || !worktree.path.slice(0, cut).endsWith(AGENT_DIR)) return undefined;
  return name.slice(0, AGENT_PREFIX.length + AGENT_ID_LENGTH);
}

function rowsBySession(rows: ReadonlyArray<Familiar>): Map<string, Familiar[]> {
  const bySession = new Map<string, Familiar[]>();
  for (const row of rows) {
    if (!row.session) continue;
    const same = bySession.get(row.session.id);
    if (same) same.push(row);
    else bySession.set(row.session.id, [row]);
  }
  return bySession;
}

/**
 * The one row of the parent session that a child goes under: one in the child's
 * repository when there is one, and not a subagent worktree of its own.
 */
function parentRow(child: Familiar, candidates: ReadonlyArray<Familiar>): Familiar | undefined {
  const score = (row: Familiar) => (row.repoId === child.repoId ? 2 : 0) + (subagentId(row) ? 0 : 1);
  return candidates.reduce<Familiar | undefined>(
    (best, row) => (best && score(best) >= score(row) ? best : row),
    undefined,
  );
}

/** Whether `target` is `from` or one of its ancestors. */
function reaches(links: ReadonlyMap<Familiar, Familiar>, from: Familiar, target: Familiar): boolean {
  for (let at: Familiar | undefined = from; at; at = links.get(at)) {
    if (at === target) return true;
  }
  return false;
}

/** Each row's parent row. A link that would close a circle is left out. */
export function linkParents(rows: ReadonlyArray<Familiar>): Map<Familiar, Familiar> {
  const bySession = rowsBySession(rows);
  const links = new Map<Familiar, Familiar>();
  for (const row of rows) {
    const parent = row.parent ? parentRow(row, bySession.get(row.parent) ?? []) : undefined;
    if (parent && !reaches(links, parent, row)) links.set(row, parent);
  }
  return links;
}

const urgency = (state: WorktreeState) => WORKTREE_STATES.indexOf(state);

interface Forest {
  links: ReadonlyMap<Familiar, Familiar>;
  /** The rows under each parent, the subtree with the most urgent row first. */
  children: ReadonlyMap<Familiar, ReadonlyArray<Familiar>>;
  roots: ReadonlyArray<Familiar>;
  /** The most urgent state of a row and everything under it, lower being more urgent. */
  rank: (row: Familiar) => number;
  keys: ReadonlyMap<Familiar, string>;
}

function descendants(forest: Pick<Forest, 'children'>, row: Familiar): Familiar[] {
  return (forest.children.get(row) ?? []).flatMap((child) => [child, ...descendants(forest, child)]);
}

function childLists(rows: ReadonlyArray<Familiar>, links: ReadonlyMap<Familiar, Familiar>): Map<Familiar, Familiar[]> {
  const children = new Map<Familiar, Familiar[]>();
  for (const row of rows) {
    const parent = links.get(row);
    if (!parent) continue;
    const siblings = children.get(parent);
    if (siblings) siblings.push(row);
    else children.set(parent, [row]);
  }
  return children;
}

function growForest(rows: ReadonlyArray<Familiar>): Forest {
  const links = linkParents(rows);
  const children = childLists(rows, links);
  const ranks = new Map<Familiar, number>();
  const rank = (row: Familiar) => {
    let value = ranks.get(row);
    if (value === undefined) {
      value = Math.min(...[row, ...descendants({ children }, row)].map((each) => urgency(each.state)));
      ranks.set(row, value);
    }
    return value;
  };
  const byRank = (a: Familiar, b: Familiar) => rank(a) - rank(b);
  for (const siblings of children.values()) siblings.sort(byRank);
  const roots = rows.filter((row) => children.has(row) && !links.has(row)).sort(byRank);
  return { links, children, roots, rank, keys: familiarKeys(rows) };
}

/** The matching rows and every ancestor of one. */
function shownRows(forest: Forest, matching: ReadonlySet<Familiar>): Set<Familiar> {
  const shown = new Set<Familiar>();
  for (const row of matching) {
    for (let at: Familiar | undefined = row; at && !shown.has(at); at = forest.links.get(at)) shown.add(at);
  }
  return shown;
}

function attentionOf(below: ReadonlyArray<Familiar>): Attention | undefined {
  if (below.length === 0) return undefined;
  const state = WORKTREE_STATES[Math.min(...below.map((row) => urgency(row.state)))];
  return { state, count: below.filter((row) => row.state === state).length };
}

interface Walk {
  forest: Forest;
  shown: ReadonlySet<Familiar>;
  matching: ReadonlySet<Familiar>;
  collapsed: ReadonlySet<string>;
  out: TreeRow[];
}

const shownChildren = (walk: Walk, row: Familiar) =>
  (walk.forest.children.get(row) ?? []).filter((child) => walk.shown.has(child));

/** The matching rows under a row, whether or not a collapse hides them. */
const matchesBelow = ({ forest, matching }: Walk, row: Familiar): number =>
  descendants(forest, row).filter((each) => matching.has(each)).length;

const matchesFrom = (walk: Walk, row: Familiar): number => matchesBelow(walk, row) + (walk.matching.has(row) ? 1 : 0);

/** The name of the parent's repository when a row left it; an unattached row is in none, so left none. */
function leftRepo(row: Familiar, parent: Familiar | undefined): string | undefined {
  if (!parent || !row.repoId || parent.repoId === row.repoId) return undefined;
  return (parent.repoId && parent.repoName) || '';
}

/**
 * Adds a row and what is under it. `trail` says, for each level above, whether
 * the row on the way at that level is followed by a sibling.
 */
function walkRow(walk: Walk, row: Familiar, trail: ReadonlyArray<boolean>): void {
  const children = shownChildren(walk, row);
  const collapsed = children.length > 0 && walk.collapsed.has(walk.forest.keys.get(row) ?? '');
  walk.out.push({
    row,
    guides: trail.map((more, level): Guide => {
      if (level < trail.length - 1) return more ? 'pass' : 'blank';
      return more ? 'tee' : 'elbow';
    }),
    dimmed: !walk.matching.has(row),
    collapsible: children.length > 0,
    collapsed,
    hidden: collapsed ? matchesBelow(walk, row) : 0,
    attention: attentionOf(descendants(walk.forest, row)),
    parentRepo: leftRepo(row, walk.forest.links.get(row)),
  });
  if (collapsed) return;
  children.forEach((child, at) => walkRow(walk, child, [...trail, at < children.length - 1]));
}

/**
 * Walks the trees of the rows that name an unlisted parent, and the childless
 * ones beside them, into one group for each name.
 */
function endedParents(walk: Walk, all: ReadonlyArray<Familiar>): EndedParent[] {
  const { links, children, rank } = walk.forest;
  const shows = (row: Familiar) => (children.has(row) ? walk.shown : walk.matching).has(row);
  const named = all.filter((row) => row.parentName && !links.has(row) && shows(row)).sort((a, b) => rank(a) - rank(b));
  const groups = new Map<string, { rows: Familiar[]; matches: number }>();
  for (const row of named) {
    const name = row.parentName ?? '';
    const group = groups.get(name) ?? { rows: [], matches: 0 };
    groups.set(name, group);
    group.matches += matchesFrom(walk, row);
    if (!children.has(row)) {
      group.rows.push(row);
      continue;
    }
    const from = walk.out.length;
    walkRow(walk, row, []);
    group.rows.push(...walk.out.slice(from).map((node) => node.row));
  }
  return Array.from(groups, ([name, group]) => ({ name, ...group }));
}

/**
 * The trees and the rows outside them. `all` is every row before the filters,
 * `matching` those that pass them, and `collapsed` the keys of the closed rows.
 */
export function buildLineage(
  all: ReadonlyArray<Familiar>,
  matching: ReadonlySet<Familiar>,
  collapsed: ReadonlySet<string>,
): Lineage {
  const forest = growForest(all);
  const walk: Walk = { forest, shown: shownRows(forest, matching), matching, collapsed, out: [] };
  const roots = forest.roots.filter((root) => !root.parentName && walk.shown.has(root));
  for (const root of roots) walkRow(walk, root, []);
  const treeMatches = roots.reduce((total, root) => total + matchesFrom(walk, root), 0);
  const ended = endedParents(walk, all);
  const flat = all.filter(
    (row) => matching.has(row) && !row.parentName && !forest.links.has(row) && !forest.children.has(row),
  );
  return { trees: walk.out, treeCount: roots.length, treeMatches, ended, flat };
}

/** The rows lineage shows for these filters: the matching ones and their ancestors, less what is collapsed. */
export function visibleInLineage(
  all: ReadonlyArray<Familiar>,
  matching: ReadonlySet<Familiar>,
  collapsed: ReadonlySet<string>,
): Familiar[] {
  const { trees, ended, flat } = buildLineage(all, matching, collapsed);
  return [...new Set([...trees.map((node) => node.row), ...ended.flatMap((parent) => parent.rows), ...flat])];
}

/** Whether `ancestor` is above `row`. */
export function isUnder(links: ReadonlyMap<Familiar, Familiar>, row: Familiar, ancestor: Familiar): boolean {
  return row !== ancestor && reaches(links, row, ancestor);
}
