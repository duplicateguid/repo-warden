import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { SearchPRInfo } from '../../api/client';
import { DEFAULT_DISPLAY_FIELDS } from '../../components/pr/PRRows';
import type { PullRequestListProps } from '../../views/usePullRequests';
import { FIXTURE_PR } from '../fixturePR';
import { renderUnderSkin } from '../primitives/skinFixture';
import { PR_TEXT } from '../pullRequestShared';
import { PullRequestList } from './PullRequestList';

vi.mock('../../api/client', () => ({
  api: { getConfig: vi.fn().mockResolvedValue({}), updateConfig: vi.fn().mockResolvedValue(undefined) },
}));

const MINE = 'Mine';
const THEIRS = 'Theirs';
const EMPTY_GROUP = 'No pull requests here';
const LONG_TITLE = `feat: ${'a very long pull request title '.repeat(12)}end`;

const pr = (number: number, overrides: Partial<SearchPRInfo> = {}): SearchPRInfo => ({
  ...FIXTURE_PR,
  number,
  title: `change ${number}`,
  repoFullName: 'acme/widgets',
  ...overrides,
});

const PRS = [
  pr(1, { reviewDecision: 'APPROVED' }),
  pr(2, { reviewDecision: 'CHANGES_REQUESTED', checkStatus: 'fail', author: 'sam', repoFullName: 'acme/gears' }),
  pr(3, { isDraft: true, checkStatus: 'pending', author: 'app/dependabot', createdAt: '' }),
  pr(4, { reviewDecision: '', checkStatus: '', baseBranch: '', author: 'kim' }),
];

function show(overrides: Partial<PullRequestListProps> = {}) {
  const props: PullRequestListProps = {
    prs: PRS,
    totalCount: PRS.length,
    loading: false,
    error: '',
    displayFields: DEFAULT_DISPLAY_FIELDS,
    expandedView: false,
    layout: 'b',
    isMine: (p) => p.author === 'you',
    hideFailing: false,
    onToggleHideFailing: vi.fn(),
    hasDependabot: false,
    dependabotOnly: false,
    onToggleDependabotOnly: vi.fn(),
    isSelected: () => false,
    selectedCount: 0,
    onToggle: vi.fn(),
    bulkLoading: false,
    onBulkAction: vi.fn(),
    onRefresh: vi.fn(),
    onRetry: vi.fn(),
    ...overrides,
  };
  renderUnderSkin('tarot', <PullRequestList {...props} />);
  return props;
}

const group = (name: string) => within(screen.getByRole('rowgroup', { name }));
const button = (name: string | RegExp) => screen.getByRole('button', { name });
const headers = () => screen.getAllByRole('columnheader').map((h) => h.textContent);
const groupNames = () =>
  screen
    .getAllByRole('rowgroup')
    .map((g) => g.getAttribute('aria-label'))
    .filter(Boolean);

beforeEach(() => localStorage.clear());

describe('Tarot pull request list', () => {
  it('groups by mine and theirs by default', () => {
    show();

    expect(groupNames()).toEqual([MINE, THEIRS]);
    expect(group(MINE).getByText('change 1')).toBeInTheDocument();
    expect(group(THEIRS).getByText('change 2')).toBeInTheDocument();
    expect(screen.getByRole('rowheader', { name: 'Theirs (3)' })).toBeInTheDocument();
  });

  it('draws one table, so the columns of all groups line up', () => {
    show();

    expect(screen.getAllByRole('table')).toHaveLength(1);
    expect(headers()).toHaveLength(9);
    expect(screen.getByRole('rowheader', { name: 'Mine (1)' })).toHaveAttribute('colspan', '9');
  });

  it('draws every column of a row', () => {
    show({ prs: [PRS[0]] });

    expect(headers()).toEqual(['Selected', 'State', 'Repository', 'Pull request', 'Author', 'Checks', 'Diff', 'Age', 'Into']);
    const row = group(MINE);
    expect(row.getByText('Ready to merge')).toBeInTheDocument();
    expect(row.getByTitle('acme/widgets#1')).toHaveTextContent('widgets#1');
    expect(row.getByTestId('repo-sigil')).toBeInTheDocument();
    expect(row.getByRole('link', { name: 'change 1' })).toHaveAttribute('href', FIXTURE_PR.url);
    expect(row.getByText('Passing')).toBeInTheDocument();
    // The check is an outlined chip in the colour of its result; the state leads with a dot of its own colour.
    expect(row.getByText('Passing')).toHaveClass('border', 'text-[var(--arc-accent-green)]');
    expect(row.getByText('Ready to merge')).toHaveClass('text-[var(--arc-accent-green)]');
    expect(row.getByText('Ready to merge').querySelector('[aria-hidden="true"]')).toHaveClass('rounded-full', 'bg-current');
    expect(row.getByText('+1')).toBeInTheDocument();
    expect(row.getByText('main')).toBeInTheDocument();
    expect(row.queryByText(FIXTURE_PR.bodySnippet)).not.toBeInTheDocument();
  });

  it('keeps a long title to one cell, with the whole title as its tooltip', () => {
    show({ prs: [pr(9, { title: LONG_TITLE })], expandedView: true });


    const cell = screen.getByRole('link', { name: LONG_TITLE }).closest('td');
    expect(cell).toHaveAttribute('title', LONG_TITLE);
    expect(cell).toHaveAttribute('data-grow', 'true');
    expect(cell?.textContent).toBe(LONG_TITLE);
  });

  it('says so in an empty group', () => {
    show({ prs: [PRS[0]] });

    expect(screen.getByRole('rowheader', { name: 'Theirs (0)' })).toBeInTheDocument();
    expect(screen.getByText(EMPTY_GROUP)).toBeInTheDocument();
  });

  it('handles every pull request being in one state', async () => {
    show({ prs: [PRS[0], pr(5, { reviewDecision: 'APPROVED' })] });

    expect(button('All 2')).toHaveAttribute('aria-pressed', 'true');
    expect(button('Ready to merge 2')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Draft/ })).not.toBeInTheDocument();
    await userEvent.click(button('State'));
    expect(groupNames()).toEqual(['Ready to merge']);
  });

  it('filters by a state chip and clears it on a second click', async () => {
    show();

    await userEvent.click(button('Checks failing 1'));
    expect(screen.getByText('change 2')).toBeInTheDocument();
    expect(screen.queryByText('change 1')).not.toBeInTheDocument();
    await userEvent.click(button('Checks failing 1'));
    expect(screen.getByText('change 1')).toBeInTheDocument();
    await userEvent.click(button('Draft 1'));
    await userEvent.click(button('All 4'));
    expect(screen.getAllByRole('link')).toHaveLength(4);
  });

  it('groups by repository and by state', async () => {
    show();

    await userEvent.click(button('Repository'));
    expect(groupNames()).toEqual(['acme/widgets', 'acme/gears']);
    await userEvent.click(button('State'));
    expect(groupNames()).toEqual(['Draft', 'Checks failing', 'Ready to merge', 'Awaiting review']);
    await userEvent.click(button('Mine/theirs'));
    expect(groupNames()).toEqual([MINE, THEIRS]);
  });

  it.each([
    ['ci_status', 'Checks'],
    ['diff_stats', 'Diff'],
    ['age', 'Age'],
    ['target_branch', 'Into'],
  ])('hides the column when %s is off', (field, header) => {
    show({ displayFields: { ...DEFAULT_DISPLAY_FIELDS, [field]: false } });

    expect(headers()).not.toContain(header);
  });

  it('drops the State column, but not the chips, when neither review nor draft is shown', () => {
    show({ displayFields: { ...DEFAULT_DISPLAY_FIELDS, review_decision: false, draft: false } });

    expect(headers()).not.toContain('State');
    expect(button('Ready to merge 1')).toBeInTheDocument();
  });

  it('groups only what the chosen chip leaves', async () => {
    show({ prs: [PRS[0]] });
    await userEvent.click(button('Ready to merge 1'));
    await userEvent.click(button('Repository'));

    expect(groupNames()).toEqual(['acme/widgets']);
  });

  it('toggles a row and marks the selected ones', async () => {
    const { onToggle } = show({ isSelected: (p) => p.number === 1 });

    const box = screen.getByRole('checkbox', { name: 'Select acme/widgets#1' });
    expect(box).toBeChecked();
    expect(box.closest('tr')).toHaveAttribute('data-selected', 'true');
    await userEvent.click(screen.getByRole('checkbox', { name: 'Select acme/gears#2' }));
    expect(onToggle).toHaveBeenCalledWith(PRS[1]);
  });

  it.each([
    [PR_TEXT.approve, 'auto-approve'],
    [PR_TEXT.autoMerge, 'auto-complete'],
  ])('%s acts on the visible selection only', async (label, action) => {
    const { onBulkAction } = show({ isSelected: (p) => p.number <= 2, selectedCount: 2, hasDependabot: true });

    expect(button(`${label} (2)`)).toBeEnabled();
    await userEvent.click(button('Ready to merge 1'));
    await userEvent.click(button(`${label} (1)`));
    expect(onBulkAction).toHaveBeenCalledWith(action, [PRS[0]]);
  });

  it('offers no bulk action when every selection is hidden, and disables them while busy', async () => {
    show({ isSelected: (p) => p.number === 1, selectedCount: 1, bulkLoading: true, hasDependabot: true });

    expect(button(`${PR_TEXT.approve} (1)`)).toBeDisabled();
    await userEvent.click(button('Draft 1'));
    expect(screen.queryByRole('button', { name: /^Approve \(/ })).not.toBeInTheDocument();
  });

  it('offers no bulk action without an open Dependabot pull request, as the Ledger list does', () => {
    show({ isSelected: () => true, selectedCount: 4 });

    expect(screen.queryByRole('button', { name: /^(Approve|Auto-merge) \(/ })).not.toBeInTheDocument();
  });

  it('runs the toolbar actions', async () => {
    const props = show({ hasDependabot: true });

    await userEvent.click(button(PR_TEXT.hideFailing));
    await userEvent.click(button(PR_TEXT.refresh));
    await userEvent.click(button(PR_TEXT.dependabotOnly));
    expect(props.onToggleHideFailing).toHaveBeenCalled();
    expect(props.onRefresh).toHaveBeenCalled();
    expect(props.onToggleDependabotOnly).toHaveBeenCalled();
  });

  it('shows the hide-failing filter as on', () => {
    show({ hideFailing: true, loading: true });

    expect(button(PR_TEXT.showFailing)).toHaveAttribute('aria-pressed', 'true');
    expect(button(PR_TEXT.refresh)).toBeDisabled();
  });

  it.each([
    [0, PR_TEXT.none],
    [3, PR_TEXT.noMatch],
  ])('explains an empty list of %i pull requests', (totalCount, message) => {
    show({ prs: [], totalCount });

    expect(screen.getByText(message)).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('shows a skeleton on the first load', () => {
    show({ prs: [], totalCount: 0, loading: true });

    expect(screen.queryByText(PR_TEXT.none)).not.toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('shows the error with a retry in place of the rows', async () => {
    const { onRetry } = show({ error: 'boom' });

    expect(screen.getByText('boom')).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
    await userEvent.click(button(PR_TEXT.retry));
    expect(onRetry).toHaveBeenCalled();
  });
});
