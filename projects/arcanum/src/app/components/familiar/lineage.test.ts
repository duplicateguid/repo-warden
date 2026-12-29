// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { buildLineage, familiarKeys, isUnder, linkParents, subagentId, visibleInLineage } from './lineage';
import {
  coordinator,
  familiar,
  firstAgent,
  LINEAGE_ROWS,
  loner,
  orphan,
  otherRepo,
  root,
  second,
  secondChild,
} from './lineageFixture';

const all = new Set(LINEAGE_ROWS);
const none = new Set<string>();
const ids = (rows: ReadonlyArray<{ id: string }>) => rows.map((row) => row.id);

describe('familiarKeys', () => {
  it('tells apart rows that share an id by directory, then by count', () => {
    const here = familiar({ id: 's', state: 'active', session: 'S', dir: '/a' });
    const there = familiar({ id: 's', state: 'active', session: 'S', dir: '/b' });
    const twin = familiar({ id: 's', state: 'active', session: 'S', dir: '/a' });
    expect([...familiarKeys([here, there, twin]).values()]).toEqual(['s|/a', 's|/b', 's|/a#1']);
  });

  it('keys a row without a worktree by its session directory, and one with neither by its id', () => {
    const loose = { ...familiar({ id: 's', state: 'active', session: 'S', dir: '/a' }), worktree: undefined };
    const bare = { ...loose, id: 'n', session: undefined };
    expect([...familiarKeys([loose, bare]).values()]).toEqual(['s|/a', 'n|']);
  });
});

describe('subagentId', () => {
  it.each([
    { dir: 'agent-a5820dffeeddcc', want: 'agent-a5820d' },
    { dir: 'theme-picker', want: undefined },
    { dir: '/srv/demo/agent-a5820d', want: undefined },
  ])('reads $dir as $want', ({ dir, want }) => {
    expect(subagentId(familiar({ id: 'x', state: 'parked', dir }))).toBe(want);
  });

  it('is nothing without a worktree', () => {
    expect(subagentId({ ...loner, worktree: undefined })).toBeUndefined();
  });
});

describe('linkParents', () => {
  const session = (id: string, parent?: string, over: Partial<Parameters<typeof familiar>[0]> = {}) =>
    familiar({ id, state: 'active', session: id, parent, ...over });

  it('links a row to its listed parent and leaves the rest', () => {
    const links = linkParents([root, coordinator, orphan, session('stray', 'not-listed')]);
    expect([...links]).toEqual([[coordinator, root]]);
  });

  it.each([
    { why: 'two sessions started each other', rows: [session('a', 'b'), session('b', 'a')], links: 1 },
    { why: 'a session started itself', rows: [session('a', 'a')], links: 0 },
    { why: 'three go round', rows: [session('a', 'c'), session('b', 'a'), session('c', 'b')], links: 2 },
  ])('breaks the circle when $why', ({ rows, links }) => {
    expect(linkParents(rows).size).toBe(links);
  });

  it("puts a child under the parent's row in its own repository, not a subagent worktree", () => {
    const elsewhere = session('p', undefined, { dir: '/srv/demo/other', repo: 'other' });
    const inAgent = session('p', undefined, { dir: 'agent-a999999' });
    const main = session('p', undefined, { dir: '/srv/demo/app' });
    const child = session('c', 'p');
    expect(linkParents([elsewhere, inAgent, main, child]).get(child)).toBe(main);
    const far = session('c', 'p', { repo: 'third' });
    expect(linkParents([elsewhere, far]).get(far)).toBe(elsewhere);
  });
});

describe('buildLineage', () => {
  it('draws three levels, the most urgent subtree first, and lists the rest flat', () => {
    const { trees, treeCount, flat } = buildLineage(LINEAGE_ROWS, all, none);
    expect(treeCount).toBe(2);
    expect(ids(trees.map((node) => node.row))).toEqual(['root', 'coord', 'other', 'app:a1', 'second', 'app:a2']);
    expect(trees.map((node) => node.guides)).toEqual([[], ['elbow'], ['blank', 'tee'], ['blank', 'elbow'], [], ['elbow']]);
    expect(trees.map((node) => node.collapsible)).toEqual([true, true, false, false, true, false]);
    expect(trees.map((node) => node.attention)).toEqual([
      { state: 'needs-you', count: 1 },
      { state: 'needs-you', count: 1 },
      undefined,
      undefined,
      { state: 'at-risk', count: 1 },
      undefined,
    ]);
    expect(trees.map((node) => node.parentRepo)).toEqual([undefined, undefined, 'app', undefined, undefined, undefined]);
    expect(trees.every((node) => !node.dimmed)).toBe(true);
    expect(ids(flat)).toEqual(ids([loner]));
  });

  it('groups the rows of an unlisted parent under its name, with what is under them', () => {
    const quiet = familiar({ id: 'quiet', state: 'resting', session: 'Quiet', parentName: 'Old plan' });
    const lead = familiar({ id: 'lead', state: 'resting', session: 'Lead', parentName: 'Old plan' });
    const leaf = familiar({ id: 'leaf', state: 'needs-you', session: 'Leaf', parent: 'lead' });
    const rows = [leaf, quiet, lead, orphan];
    const { trees, treeCount, ended, flat } = buildLineage(rows, new Set(rows), none);
    expect(ended.map((group) => [group.name, ids(group.rows)])).toEqual([
      ['Old plan', ['lead', 'leaf', 'quiet']],
      ['An ended session', ['app:a3']],
    ]);
    expect(ids(trees.map((node) => node.row))).toEqual(['lead', 'leaf']);
    expect(treeCount).toBe(0);
    expect(flat).toEqual([]);
  });

  it('keeps a named row only while it or something under it matches', () => {
    const lead = familiar({ id: 'lead', state: 'resting', session: 'Lead', parentName: 'Old plan' });
    const leaf = familiar({ id: 'leaf', state: 'active', session: 'Leaf', parent: 'lead' });
    const rows = [lead, leaf, orphan];
    expect(buildLineage(rows, new Set([leaf]), none).ended).toEqual([{ name: 'Old plan', rows: [lead, leaf], matches: 1 }]);
    expect(buildLineage(rows, new Set<typeof lead>(), none).ended).toEqual([]);
  });

  it('continues a line past a child that has children of its own', () => {
    const mid = familiar({ id: 'mid', state: 'needs-you', session: 'Mid', parent: 'root' });
    const leaf = familiar({ id: 'leaf', state: 'active', session: 'Leaf', parent: 'mid' });
    const last = familiar({ id: 'last', state: 'landed', session: 'Last', parent: 'root' });
    const rows = [root, mid, leaf, last];
    const { trees } = buildLineage(rows, new Set(rows), none);
    expect(trees.map((node) => node.guides)).toEqual([[], ['tee'], ['pass', 'elbow'], ['elbow']]);
  });

  it("names the parent's repository only on a row that left it", () => {
    const loose = { ...familiar({ id: 'u', state: 'active', session: 'U', parent: 'root' }), repoId: undefined };
    const rows = [root, loose];
    expect(buildLineage(rows, new Set(rows), none).trees.map((node) => node.parentRepo)).toEqual([undefined, undefined]);
    const kept = familiar({ id: 'kept', state: 'active', session: 'K', parent: 'u' });
    const under = buildLineage([loose, kept], new Set([kept]), none).trees;
    expect(under.map((node) => node.parentRepo)).toEqual([undefined, '']);
  });

  it('hides what a collapsed row has under it and counts it, keeping its attention', () => {
    const closed = new Set([familiarKeys(LINEAGE_ROWS).get(root)!]);
    const { trees, treeMatches } = buildLineage(LINEAGE_ROWS, all, closed);
    expect(treeMatches).toBe(6);
    expect(ids(trees.map((node) => node.row))).toEqual(['root', 'second', 'app:a2']);
    expect(trees[0]).toMatchObject({ collapsed: true, collapsible: true, hidden: 3, attention: { state: 'needs-you', count: 1 } });
    expect(trees[1]).toMatchObject({ collapsed: false, hidden: 0 });
  });

  it('keeps the ancestors of a match, dimmed, and only the matching rows outside the trees', () => {
    const { trees, treeCount, treeMatches, flat } = buildLineage(LINEAGE_ROWS, new Set([firstAgent, orphan]), none);
    expect(treeCount).toBe(1);
    expect(treeMatches).toBe(1);
    expect(ids(trees.map((node) => node.row))).toEqual(['root', 'coord', 'app:a1']);
    expect(trees.map((node) => node.dimmed)).toEqual([true, true, false]);
    // A sibling that is filtered out leaves no line to it.
    expect(trees[2].guides).toEqual(['blank', 'elbow']);
    // The pill speaks of every row below, shown or not.
    expect(trees[0].attention).toEqual({ state: 'needs-you', count: 1 });
    expect(ids(flat)).toEqual([]);
  });

  it('counts each matching row once, whichever rows match and are collapsed', () => {
    const lead = familiar({ id: 'lead', state: 'resting', session: 'Lead', parentName: 'Old plan' });
    const leaf = familiar({ id: 'leaf', state: 'landed', repo: 'dots', parent: 'lead' });
    const rows = [...LINEAGE_ROWS, lead, leaf];
    const everyKey = new Set(familiarKeys(rows).values());
    for (let mask = 0; mask < 2 ** rows.length; mask++) {
      const matching = new Set(rows.filter((_, at) => mask & (1 << at)));
      const totals = [none, everyKey].map((collapsed) => {
        const { treeMatches, ended, flat } = buildLineage(rows, matching, collapsed);
        return treeMatches + ended.reduce((total, group) => total + group.matches, 0) + flat.length;
      });
      expect(totals).toEqual([matching.size, matching.size]);
    }
  });

  it('counts only the matching rows a collapse hides', () => {
    const closed = new Set([familiarKeys(LINEAGE_ROWS).get(root)!]);
    const { trees, treeMatches } = buildLineage(LINEAGE_ROWS, new Set([firstAgent]), closed);
    expect(trees).toHaveLength(1);
    expect(trees[0]).toMatchObject({ row: root, hidden: 1 });
    expect(treeMatches).toBe(1);
  });

  it('shows a matching parent with no matching child as a root that cannot collapse', () => {
    const { trees, flat } = buildLineage(LINEAGE_ROWS, new Set([second]), none);
    expect(trees).toHaveLength(1);
    expect(trees[0]).toMatchObject({ row: second, collapsible: false, dimmed: false });
    expect(flat).toEqual([]);
  });

  it('puts an unrelated tree nowhere when nothing in it matches', () => {
    const { trees, treeCount } = buildLineage(LINEAGE_ROWS, new Set([secondChild, otherRepo, coordinator]), none);
    expect(treeCount).toBe(2);
    expect(ids(trees.map((node) => node.row))).toEqual(['root', 'coord', 'other', 'second', 'app:a2']);
  });
});

describe('visibleInLineage', () => {
  it.each([
    { what: 'every row', matching: LINEAGE_ROWS, collapsed: [] as string[], want: ids(LINEAGE_ROWS) },
    { what: 'the ancestors of a match', matching: [firstAgent], collapsed: [], want: ids([root, coordinator, firstAgent]) },
    { what: 'nothing under a closed row', matching: LINEAGE_ROWS, collapsed: ['root'], want: ids([root, second, secondChild, loner, orphan]) },
  ])('shows $what', ({ matching, collapsed, want }) => {
    const keys = familiarKeys(LINEAGE_ROWS);
    const closed = new Set(LINEAGE_ROWS.filter((row) => collapsed.includes(row.id)).map((row) => keys.get(row)!));
    expect(ids(visibleInLineage(LINEAGE_ROWS, new Set(matching), closed)).sort()).toEqual([...want].sort());
  });
});

describe('isUnder', () => {
  const links = linkParents(LINEAGE_ROWS);

  it.each([
    { row: firstAgent, ancestor: root, want: true },
    { row: coordinator, ancestor: coordinator, want: false },
    { row: root, ancestor: firstAgent, want: false },
    { row: loner, ancestor: root, want: false },
  ])('is $want', ({ row, ancestor, want }) => {
    expect(isUnder(links, row, ancestor)).toBe(want);
  });
});
