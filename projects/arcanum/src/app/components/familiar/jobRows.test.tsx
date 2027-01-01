/** What the Sessions tab shows of an agent session that Arcanum runs in a job. */
import { render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import type { Familiar } from '../../api/client';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import { ENDED, REPOS, sessionJob } from '../jobs/jobsFixture';
import { FamiliarDetails } from './FamiliarDetails';
import { JobMark } from './familiarColumns';
import { familiarLocation, familiarName, familiarReason, matchesFamiliar } from './familiarRows';
import { spyActions } from './listPropsFixture';
import { withSessionJobs } from './sessionJobs';

vi.mock('../jobs/jobStore', () => ({ refreshJobs: vi.fn() }));

const NOW = Date.parse('2026-01-01T12:03:10Z');
const rowOf = (job = sessionJob()): Familiar => withSessionJobs({ ...FIXTURE_FAMILIARS, rows: [], unattached: [] }, [job], REPOS).rows[0];
const show = (row: Familiar) => {
  render(<FamiliarDetails row={row} actions={spyActions()} now={() => NOW} />, { wrapper: MemoryRouter });
  return screen.getByRole('complementary');
};

describe('the row of a session job', () => {
  it('is named and found by its job and what that was for', () => {
    const row = rowOf();
    expect(familiarName(row)).toBe('Claude in golem');
    expect(familiarLocation(row)).toBe('Work on these with an agent');
    expect(familiarReason(row)).toBe('The session is running');
    expect(familiarReason(rowOf(sessionJob(ENDED)))).toBe('The session has ended');
    expect(matchesFamiliar(row, 'work on these')).toBe(true);
    expect(matchesFamiliar(row, 'elsewhere')).toBe(false);
  });

  it('has the buttons of the job and a link to it, and none of a worktree', () => {
    const pane = show(rowOf());
    expect(pane.querySelector('header')).toHaveTextContent("In the repository's own checkout");
    const section = within(screen.getByRole('region', { name: 'Job' }));
    expect(section.getByText(/Started by Arcanum for “Work on these with an agent”/)).toBeInTheDocument();
    expect(section.getByRole('link', { name: 'Show in Jobs' })).toHaveAttribute('href', '/familiars?tab=jobs&job=ses');
    expect(section.getAllByRole('button').map(({ textContent }) => textContent)).toEqual(['Open terminal', 'End']);
    expect(screen.queryByRole('group', { name: 'Actions' })).toBeNull();
  });

  it('says that an ended one has ended, and offers to resume it', () => {
    const pane = show(rowOf(sessionJob({ ...ENDED, session: { tool: 'claude', kind: 'future', id: 's1' } })));
    expect(pane.querySelector('header')).toHaveTextContent('Ended 2 h ago');
    expect(screen.getByText('Started by Arcanum.', { exact: false })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Resume' })).toBeInTheDocument();
  });

  it('keeps the actions of the worktree for one that is live in it, with a terminal of its own', () => {
    show({ ...FIXTURE_FAMILIARS.rows[0], job: sessionJob() });
    const actions = within(screen.getByRole('group', { name: 'Actions' }));
    expect(actions.getByRole('button', { name: /^New terminal/ })).toBeInTheDocument();
    expect(actions.queryByRole('button', { name: /^Open(:| terminal)/ })).toBeNull();
  });

  it.each([
    { what: 'a session job', job: sessionJob(), marks: 1 },
    { what: 'no job', job: undefined, marks: 0 },
  ])('marks $what in the table', ({ job, marks }) => {
    render(<JobMark job={job} />);
    expect(screen.queryAllByTitle('Started by Arcanum, in a job')).toHaveLength(marks);
  });
});
