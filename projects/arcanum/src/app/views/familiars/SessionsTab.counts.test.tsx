import { fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import type { Familiar, WorktreeState } from '../../api/client';
import { FAMILIAR_GROUPINGS } from '../../components/familiar/familiarRows';
import { familiarsLink, type FamiliarsLinkFields } from '../../components/familiar/familiarsLink';
import { familiar, LINEAGE_ROWS } from '../../components/familiar/lineageFixture';
import { ShellProvider } from '../../shell/ShellContext';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import { FamiliarList } from '../../skins/ledger/FamiliarList';
import { FamiliarStateFilter } from '../../skins/ledger/FamiliarStateFilter';
import { SessionsTab } from './SessionsTab';
import type { FamiliarListProps, FamiliarStateFilterProps } from '../useFamiliars';

vi.mock('../../skins/SkinSlot', () => ({
  SkinSlot: (props: (FamiliarListProps | FamiliarStateFilterProps) & { name: string }) =>
    props.name === 'familiarStateFilter' ? (
      <FamiliarStateFilter {...(props as FamiliarStateFilterProps)} />
    ) : (
      <FamiliarList {...(props as FamiliarListProps)} />
    ),
}));

/** An ended session's child with rows of its own, so that a named group has rows to fade too. */
const lead = familiar({ id: 'lead', state: 'resting', session: 'Lead', parentName: 'Old plan' });
const leaf = familiar({ id: 'app:a4', state: 'landed', repo: 'dots', dir: 'agent-a4444444444', branch: 'block/four', parent: 'lead' });
const loose: Familiar = { ...familiar({ id: 'loose', state: 'active', session: 'Loose', parent: 'root' }), repoId: undefined, repoName: undefined };
const ROWS = [...LINEAGE_ROWS, lead, leaf];

const REPOS = ['app', 'dots'].map((id) => ({ id, name: id }));

function show(fields: FamiliarsLinkFields) {
  const data = { ...FIXTURE_FAMILIARS, rows: ROWS, unattached: [loose] };
  return render(
    <ShellProvider>
      <MemoryRouter initialEntries={[familiarsLink(fields)]}>
        <SessionsTab familiars={{ data, available: true, loading: false, error: '', reload: vi.fn() }} repos={REPOS} />
      </MemoryRouter>
    </ShellProvider>,
  );
}

/** The number on the chosen state filter. */
function filterCount(): number {
  const pills = within(screen.getByRole('group', { name: 'Filter by state' })).getAllByRole('button');
  return Number(pills.find((pill) => pill.getAttribute('aria-pressed') === 'true')?.textContent?.match(/\d+$/)?.[0]);
}

/** The rows each heading says it has, added up: `(3)`, `(3 + 1 faded)` or `(2 trees, 3 rows + 1 faded)`. */
const headingTotal = () =>
  screen
    .queryAllByRole('rowheader')
    .map((heading) => Number(/(\d+)(?: rows?)?(?: \+ \d+ faded)?\)$/.exec(heading.textContent ?? '')?.[1]))
    .reduce((total, count) => total + count, 0);

/** A few of the combinations `buildLineage` is tried with: each one renders the page. */
const STATES: ReadonlyArray<WorktreeState | null> = [null, 'parked', 'landed'];
const FILTERS = STATES.flatMap((state) =>
  [
    { repo: null, q: '' },
    { repo: 'dots', q: '' },
    { repo: null, q: 'block' },
    { repo: 'app', q: 'block' },
  ].map((filter) => ({ state, ...filter })),
);

describe('the counts of the Familiars page', () => {
  it.each(FAMILIAR_GROUPINGS)('agree with the filter, grouped by %s', (group) => {
    for (const filter of FILTERS) {
      const { unmount } = show({ ...filter, group });
      expect({ ...filter, total: headingTotal() }).toEqual({ ...filter, total: filterCount() });
      unmount();
    }
  });

  it('agree with the filter while a tree is collapsed', () => {
    show({ group: 'lineage', q: 'block' });
    fireEvent.click(screen.getByRole('button', { name: 'Collapse Plan the work' }));
    expect(screen.queryByRole('button', { name: 'Collapse Coordinate' })).toBeNull();
    expect(headingTotal()).toBe(filterCount());
  });
});
