import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Job } from '../../api/client';
import { ENDED, fixJob, job, REPOS, sessionJob } from './jobsFixture';
import { JobTable } from './JobTable';

const NOW = Date.parse('2026-01-01T10:02:00Z');
const PR = 'https://github.com/o/r/pull/88';

function show(jobs: Job[], { selected, waiting }: { selected?: string; waiting?: ReadonlySet<string> } = {}) {
  const onSelect = vi.fn();
  render(<JobTable title="Running" jobs={jobs} repos={REPOS} waiting={waiting} selected={selected} onSelect={onSelect} now={NOW} empty="Nothing is running." />);
  return onSelect;
}
const cells = (at = 1) => within(screen.getAllByRole('row')[at]).getAllByRole('cell').map((cell) => cell.textContent);

describe('JobTable', () => {
  it('says that it is empty, in place of a table', () => {
    show([]);
    expect(screen.getByRole('heading')).toHaveTextContent('Running (0)');
    expect(screen.getByText('Nothing is running.')).toBeInTheDocument();
    expect(screen.queryByRole('table')).toBeNull();
  });

  it.each([
    { what: 'a command', one: job({ state: 'running', finishedAt: undefined }), want: ['commandgit gc', 'golem', 'running', '2:00'] },
    { what: 'an agent session', one: sessionJob(), want: ['agentClaude in golem', 'golem', 'running', '2:00'] },
    { what: 'a fix', one: fixJob(), want: ['agentFix 2 CVEs', 'golem', 'step 3 of 6: agent', '2:00'] },
    { what: 'a job without a repository', one: job({ kind: 'cantrip', repoId: undefined, state: 'queued', finishedAt: undefined }), want: ['cantripgit gc', '—', 'queued', '2:00'] },
  ])('lists $what: kind, name, target, state and time', ({ one, want }) => {
    show([one]);
    expect(screen.getByRole('table', { name: 'Running' })).toBeInTheDocument();
    expect(cells()).toEqual(want);
  });

  it('says which session waits for the user', () => {
    show([sessionJob()], { waiting: new Set(['s1']) });
    expect(cells()[2]).toBe('needs you');
  });

  it.each(['queued', 'running', 'done', 'failed', 'cancelled', 'interrupted'] as const)('marks the state %s beside its words', (state) => {
    show([job({ state })]);
    const cell = screen.getByText(state).parentElement!;
    expect(cell.querySelectorAll('[aria-hidden="true"]')).toHaveLength(1);
  });

  it('selects a job by its name or anywhere on its row, once', () => {
    const onSelect = show([job(), sessionJob()], { selected: 'j1' });
    const button = screen.getByRole('button', { name: 'Claude in golem' });
    expect(screen.getByRole('button', { name: 'git gc' })).toHaveAttribute('aria-pressed', 'true');
    expect(button).toHaveAttribute('aria-pressed', 'false');
    fireEvent.click(button);
    expect(onSelect).toHaveBeenCalledExactlyOnceWith('ses');
    fireEvent.click(screen.getAllByText('golem')[0]);
    expect(onSelect).toHaveBeenLastCalledWith('j1');
  });

  it('leads to the pull request of a fix, without selecting its row', () => {
    const onSelect = show([fixJob({ ...ENDED, fix: { step: 6, prUrl: PR } })]);
    const link = screen.getByRole('link', { name: 'draft PR 88' });
    expect(link).toHaveAttribute('href', PR);
    link.addEventListener('click', (event) => event.preventDefault());
    fireEvent.click(link);
    expect(onSelect).not.toHaveBeenCalled();
  });
});
