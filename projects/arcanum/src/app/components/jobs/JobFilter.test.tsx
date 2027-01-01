import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { JobFilter as LedgerFilter } from '../../skins/ledger/JobFilter';
import { JobFilter as TarotFilter } from '../../skins/tarot/JobFilter';
import { JOB_FILTER_GROUP_LABEL } from './jobFilterOptions';
import type { JobFilter } from './jobModel';
import { fixJob, job, sessionJob } from './jobsFixture';

const JOBS = [job({ state: 'running' }), sessionJob(), fixJob(), job({ state: 'failed' }), job()];

describe.each([
  { skin: 'Tarot', Filter: TarotFilter },
  { skin: 'Ledger', Filter: LedgerFilter },
])('$skin job filter', ({ Filter }) => {
  const show = (selected: JobFilter = 'all', jobs = JOBS) => {
    const onSelect = vi.fn();
    render(<Filter jobs={jobs} waiting={new Set(['s1'])} selected={selected} onSelect={onSelect} />);
    return { onSelect, buttons: within(screen.getByRole('group', { name: JOB_FILTER_GROUP_LABEL })).getAllByRole('button') };
  };
  const names = (buttons: HTMLElement[]) => buttons.map((button) => button.getAttribute('aria-label') ?? button.textContent);
  const pressed = (buttons: HTMLElement[]) => buttons.map((button) => button.getAttribute('aria-pressed') === 'true');

  it('offers every filter with its count', () => {
    const { buttons } = show();
    expect(names(buttons)).toEqual(['All 5', 'Running 3', 'Needs you 1', 'Agent 2', 'Failed 1']);
    expect(pressed(buttons)).toEqual([true, false, false, false, false]);
  });

  it('keeps those that match nothing', () => {
    expect(names(show('all', []).buttons)).toEqual(['All 0', 'Running 0', 'Needs you 0', 'Agent 0', 'Failed 0']);
  });

  it.each([
    { press: 'Running 3', want: 'running' },
    { press: 'Needs you 1', want: 'needs-you' },
    { press: 'All 5', want: 'all' },
  ])('choosing $press selects $want', ({ press, want }) => {
    const { onSelect, buttons } = show('agent');
    expect(pressed(buttons)).toEqual([false, false, false, true, false]);
    fireEvent.click(screen.getByRole('button', { name: press }));
    expect(onSelect).toHaveBeenCalledExactlyOnceWith(want);
  });
});
