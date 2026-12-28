import { fireEvent, render, screen, within } from '@testing-library/react';
import { useState } from 'react';
import { describe, expect, it } from 'vitest';
import type { Familiar } from '../../api/client';
import type { FamiliarListProps } from '../../views/useFamiliars';
import { FAMILIAR_TEXT, FamiliarTable } from './FamiliarTable';
import { LINEAGE_TEXT } from './LineageCells';
import { familiarKeys } from './lineage';
import { listProps } from './listPropsFixture';
import { coordinator, familiar, firstAgent, LINEAGE_ROWS, loner, orphan, otherRepo, root, second } from './lineageFixture';

const props = (over: Partial<FamiliarListProps> = {}) =>
  listProps({ rows: LINEAGE_ROWS, unattached: [], allRows: LINEAGE_ROWS, groupBy: 'lineage', totalCount: LINEAGE_ROWS.length, ...over });

/** The table with the view's part played: it keeps what is selected and collapsed. */
function Table(initial: Readonly<FamiliarListProps>) {
  const [selectedId, setSelected] = useState(initial.selectedId);
  const [collapsed, setCollapsed] = useState(initial.collapsed);
  const keys = familiarKeys(initial.allRows);
  return (
    <FamiliarTable
      {...initial}
      selectedId={selectedId}
      onSelect={(row) => setSelected(row.id)}
      collapsed={collapsed}
      onToggleCollapsed={(row) => {
        const next = new Set(collapsed);
        const key = keys.get(row)!;
        if (!next.delete(key)) next.add(key);
        setCollapsed(next);
      }}
    />
  );
}

/** The data rows' name cells, in order. */
const names = () => screen.getAllByRole('row').flatMap((row) => row.querySelector('[data-grow]') ?? []);
const rowOf = (name: string) => names().find((cell) => cell.textContent?.includes(name))!.closest('tr')!;
const groupNames = () => screen.getAllByRole('rowgroup').slice(1).map((group) => group.getAttribute('aria-label'));

describe('FamiliarTable grouped by lineage', () => {
  it('nests each row under its parent and lists the rest in a second group', () => {
    render(<Table {...props()} />);
    expect(groupNames()).toEqual(['Started by a session', 'Started by An ended session', 'No known parent']);
    expect(screen.getByRole('rowheader', { name: 'Started by a session (2 trees, 6 rows)' })).toBeInTheDocument();
    expect(screen.getByRole('rowheader', { name: 'No known parent (1)' })).toBeInTheDocument();

    const guides = names().map((cell) => Array.from(cell.querySelectorAll('[data-guide]'), (guide) => guide.getAttribute('data-guide')));
    expect(guides.slice(0, 4)).toEqual([[], ['elbow'], ['blank', 'tee'], ['blank', 'elbow']]);
    const guide = names()[1].querySelector('[data-guide]')!;
    // The same width in a tight cell too, so that a child stays level with its parent's name.
    for (const step of [guide, screen.getAllByRole('button', { name: /^Collapse/ })[0]]) {
      expect(step).toHaveClass('w-[22px]', '@max-[16.5rem]/name:w-[16px]');
    }
    expect(guide.closest('.arc-wt-lines')).toHaveClass('@container/name');
    expect(rowOf('block/one')).toHaveTextContent('Subagent worktree · agent-a11111');
    expect(rowOf('block/one')).toHaveTextContent('Under Coordinate.');
    expect(rowOf('Check export')).toHaveTextContent('· parent in app');
    expect(rowOf('Plan the work')).toHaveTextContent('1 needs you');
    expect(rowOf('Release notes')).toHaveTextContent('1 at risk');
    expect(rowOf('Alone')).not.toHaveTextContent('parent in');
  });

  it('names an unlisted parent on a row outside the trees', () => {
    render(<Table {...props()} />);
    expect(screen.getByRole('rowheader', { name: 'Started by An ended session (1)' })).toBeInTheDocument();
    expect(rowOf('block/three')).toHaveTextContent('agent-a33333·subagent of An ended session');
    expect(within(rowOf('block/three')).queryByRole('link')).toBeNull();
  });

  it('collapses and expands a parent, keeping the pill and counting what it hid', () => {
    render(<Table {...props()} />);
    const collapse = screen.getByRole('button', { name: 'Collapse Plan the work' });
    expect(collapse).toHaveAttribute('aria-expanded', 'true');
    fireEvent.click(collapse);
    expect(names()).toHaveLength(5);
    expect(rowOf('Plan the work')).toHaveTextContent('1 needs you3 hidden');
    expect(screen.getByRole('rowheader', { name: 'Started by a session (2 trees, 6 rows)' })).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Expand Plan the work' }));
    expect(names()).toHaveLength(8);
  });

  it('dims the ancestors kept for a match', () => {
    render(<Table {...props({ rows: [firstAgent] })} />);
    expect(groupNames()).toEqual(['Started by a session']);
    const heading = screen.getByRole('rowheader', { name: 'Started by a session (1 tree, 1 row + 2 faded)' });
    expect(heading).toHaveAttribute('title', FAMILIAR_TEXT.faded);
    expect(rowOf('Coordinate')).toHaveTextContent(LINEAGE_TEXT.faded);
    expect(rowOf('block/one')).not.toHaveTextContent(LINEAGE_TEXT.faded);
    expect(rowOf('Plan the work')).toHaveAttribute('data-dimmed', 'true');
    expect(rowOf('Coordinate')).toHaveAttribute('data-dimmed', 'true');
    expect(rowOf('block/one')).not.toHaveAttribute('data-dimmed');
  });

  it("keeps another repository's parents over a match, and names their repository", () => {
    render(<Table {...props({ rows: [otherRepo] })} />);
    expect(screen.getByRole('rowheader', { name: 'Started by a session (1 tree, 1 row + 2 faded)' })).toBeInTheDocument();
    expect(rowOf('Coordinate')).toHaveAttribute('data-dimmed', 'true');
    expect(rowOf('Check export')).toHaveTextContent('· parent in app');
  });

  it('says so when the parent is in no repository', () => {
    const loose = { ...root, repoId: undefined, repoName: undefined };
    const rows = [loose, coordinator];
    render(<Table {...props({ rows, allRows: rows })} />);
    expect(rowOf('Coordinate')).toHaveTextContent('· parent in no repository');
  });

  it('groups under an unlisted parent while no row has a listed one', () => {
    const rows = [loner, orphan];
    render(<Table {...props({ rows, allRows: rows })} />);
    expect(groupNames()).toEqual(['Started by An ended session', 'No known parent']);
  });

  it('keeps the table to one flat list while no row has a parent', () => {
    const lonely = [loner, second];
    render(<Table {...props({ rows: lonely, allRows: lonely })} />);
    expect(screen.queryAllByRole('rowheader')).toEqual([]);
    expect(names()).toHaveLength(2);
    expect(screen.queryByRole('button', { name: /^Collapse/ })).toBeNull();
  });

  it('says how many need you', () => {
    const waiting = ['w1', 'w2'].map((id) => familiar({ id, state: 'needs-you', session: id, parent: 'root' }));
    const rows = [...waiting, root];
    render(<Table {...props({ rows, allRows: rows })} />);
    expect(rowOf('Plan the work')).toHaveTextContent('2 need you');
  });
});

describe('lineage under another grouping', () => {
  const byState = (rows: ReadonlyArray<Familiar> = LINEAGE_ROWS) => <Table {...props({ groupBy: 'state', rows })} />;

  it("names the parent under the row, linked to the parent's row", () => {
    render(byState());
    expect(rowOf('block/one')).toHaveTextContent('agent-a11111·subagent of Coordinate');
    expect(within(rowOf('Check export')).getByRole('link', { name: 'Coordinate' }).closest('span')).toHaveTextContent('started by Coordinate');
    expect(rowOf('Check export').querySelector('[data-grow]')).toHaveAttribute(
      'title',
      expect.stringContaining('started by Coordinate'),
    );
    expect(screen.queryByRole('button', { name: /^Collapse/ })).toBeNull();

    fireEvent.click(within(rowOf('block/one')).getByRole('link', { name: 'Coordinate' }));
    expect((document.activeElement as HTMLElement).dataset.familiarRow).toBe(`${coordinator.id}|${coordinator.worktree!.path}`);
    expect(document.activeElement).toHaveAttribute('aria-selected', 'true');
  });

  it('gives no link to a parent the filters hide', () => {
    render(byState([firstAgent]));
    expect(rowOf('block/one')).toHaveTextContent('subagent of Coordinate');
    expect(screen.queryByRole('link', { name: 'Coordinate' })).toBeNull();
  });

  it('leaves a row without a parent as it was', () => {
    render(byState([second]));
    expect(rowOf('Release notes')).not.toHaveTextContent('started by');
  });
});
