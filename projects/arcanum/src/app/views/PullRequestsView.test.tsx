import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { ShellProvider } from '../shell/ShellContext';
import { PullRequestsView } from './PullRequestsView';
import { isDependabotPR } from '../components/pr/PRRows';
import type { SearchPRInfo, PRDisplayFields, PRLayout } from '../api/client';

const apiMock = vi.hoisted(() => ({
  listAssignedPRs: vi.fn(),
  getConfig: vi.fn(),
  bulkPRAction: vi.fn(),
}));

const toastMock = vi.hoisted(() => ({
  success: vi.fn(),
  warning: vi.fn(),
  error: vi.fn(),
}));

vi.mock('sonner', () => ({
  toast: toastMock,
}));

vi.mock('../api/client', () => ({
  api: apiMock,
}));

// useLiveRefresh subscribes to the notification websocket; stub it out so tests
// don't open a real connection.
vi.mock('../api/notifications', () => ({
  subscribeToNotificationMessages: () => () => {},
}));

function hoursAgo(h: number): string {
  return new Date(Date.now() - h * 3600_000).toISOString();
}

// These tests cover the Ledger presenter.
vi.mock('../skins/useSkin', async () => {
  const { SKINS } = await import('../skins/registry');
  return { useSkin: () => SKINS.ledger };
});

// jsdom in this project doesn't expose localStorage by default; the view reads
// it for the hide-failing preference, so provide a minimal in-memory stub.
if (typeof globalThis.localStorage === 'undefined') {
  const store = new Map<string, string>();
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: {
      getItem: (k: string) => (store.has(k) ? store.get(k)! : null),
      setItem: (k: string, v: string) => store.set(k, String(v)),
      removeItem: (k: string) => store.delete(k),
      clear: () => store.clear(),
    },
  });
}

const ALL_FIELDS: PRDisplayFields = {
  review_decision: true,
  ci_status: true,
  diff_stats: true,
  age: true,
  target_branch: true,
  draft: true,
};

const samplePRs: SearchPRInfo[] = [
  {
    number: 482,
    title: 'Add retry/backoff to webhook delivery pipeline',
    state: 'open',
    url: 'https://example.com/482',
    reviewDecision: 'APPROVED',
    checkStatus: 'pass',
    headBranch: 'feat/retry',
    isDraft: false,
    createdAt: hoursAgo(2),
    additions: 214,
    deletions: 38,
    baseBranch: 'main',
    repoFullName: 'duplicateguid/repo-warden',
    author: 'a-chen',
    labels: [],
    role: 'reviewer',
    isTracked: true,
    bodySnippet: 'Adds exponential backoff with jitter to the outbound webhook queue.',
  },
  {
    number: 479,
    title: 'Fix flaky integration test on cluster teardown',
    state: 'open',
    url: 'https://example.com/479',
    reviewDecision: 'CHANGES_REQUESTED',
    checkStatus: 'fail',
    headBranch: 'fix/teardown',
    isDraft: false,
    createdAt: hoursAgo(5),
    additions: 12,
    deletions: 9,
    baseBranch: 'main',
    repoFullName: 'duplicateguid/repo-warden',
    author: 'm-okafor',
    labels: [],
    role: 'assignee',
    isTracked: true,
    bodySnippet: 'Stabilises the teardown race by awaiting the informer cache sync.',
  },
  {
    number: 477,
    title: 'chore(deps): bump vite from 8.0.15 to 8.0.16',
    state: 'open',
    url: 'https://example.com/477',
    reviewDecision: 'REVIEW_REQUIRED',
    checkStatus: 'pending',
    headBranch: 'dependabot/npm_and_yarn/vite-8.0.16',
    isDraft: true,
    createdAt: hoursAgo(26),
    additions: 4,
    deletions: 4,
    baseBranch: 'main',
    repoFullName: 'duplicateguid/repo-warden',
    author: 'dependabot[bot]',
    labels: [],
    role: 'author',
    isTracked: true,
    bodySnippet: 'Automated dependency update.',
  },
];

function renderView({
  layout = 'current',
  fields = ALL_FIELDS,
  expanded = false,
  prs = samplePRs,
}: {
  layout?: PRLayout;
  fields?: PRDisplayFields;
  expanded?: boolean;
  prs?: SearchPRInfo[];
} = {}) {
  apiMock.getConfig.mockResolvedValue({
    pr_display: fields,
    pr_layout: layout,
    pr_expanded_view: expanded,
  });
  apiMock.listAssignedPRs.mockResolvedValue({ prs, trackedRepos: [] });
  return render(
    <ShellProvider>
      <PullRequestsView />
    </ShellProvider>,
  );
}

describe('PullRequestsView layouts', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  // The skeleton relies on <output>'s implicit ARIA role rather than a literal
  // role="status" (Sonar S6819 flags the redundant role). Assert the mapping so
  // the accessible name and role are a tested contract, not an assumption.
  it('exposes the initial loading skeleton as a named status region', async () => {
    let resolvePRs: (v: { prs: SearchPRInfo[]; trackedRepos: string[] }) => void = () => {};
    apiMock.getConfig.mockResolvedValue({
      pr_display: ALL_FIELDS,
      pr_layout: 'current',
      pr_expanded_view: false,
    });
    apiMock.listAssignedPRs.mockReturnValue(new Promise((resolve) => { resolvePRs = resolve; }));

    render(
      <ShellProvider>
        <PullRequestsView />
      </ShellProvider>,
    );

    expect(await screen.findByRole('status', { name: 'Loading pull requests' })).toBeInTheDocument();

    resolvePRs({ prs: samplePRs, trackedRepos: [] });
    await waitFor(() => {
      expect(screen.queryByRole('status', { name: 'Loading pull requests' })).not.toBeInTheDocument();
    });
  });

  it.each<[PRLayout]>([['current'], ['a'], ['b'], ['c']])(
    'renders every PR title in the %s layout',
    async (layout) => {
      renderView({ layout });
      for (const pr of samplePRs) {
        expect(await screen.findByText(pr.title)).toBeInTheDocument();
      }
    },
  );

  it.each<[PRLayout, string, string, string]>([
    ['a', 'CI Passing', 'CI Failing', 'CI Pending'],
    ['b', 'CI Passing', 'CI Failing', 'CI Pending'],
    ['c', 'Pass', 'Fail', 'Pend'],
  ])('shows labeled CI status pills in the %s layout', async (layout, pass, fail, pending) => {
    renderView({ layout });
    expect(await screen.findByText(pass)).toBeInTheDocument();
    expect(screen.getByText(fail)).toBeInTheDocument();
    expect(screen.getByText(pending)).toBeInTheDocument();
  });

  it('renders a column header only for the status grid (Option C)', async () => {
    renderView({ layout: 'c' });
    expect(await screen.findByText('Pull request')).toBeInTheDocument();
    expect(screen.getByText('Status')).toBeInTheDocument();
    expect(screen.getByText('Diff · Age')).toBeInTheDocument();
  });

  it('does not render the grid column header for other layouts', async () => {
    renderView({ layout: 'a' });
    await screen.findByText(samplePRs[0].title);
    expect(screen.queryByText('Pull request')).not.toBeInTheDocument();
  });

  it('renders review decision, diff and target branch (Option A)', async () => {
    renderView({ layout: 'a' });
    expect(await screen.findByText('✓ Approved')).toBeInTheDocument();
    expect(screen.getByText('✗ Changes')).toBeInTheDocument();
    expect(screen.getByText('+214')).toBeInTheDocument();
    expect(screen.getAllByText(/→ main/).length).toBeGreaterThan(0);
  });

  it('shows the Dependabot author with a bot chip', async () => {
    renderView({ layout: 'c' });
    expect(await screen.findByText('dependabot[bot]')).toBeInTheDocument();
  });

  it('hides CI pills when ci_status display field is off', async () => {
    renderView({ layout: 'c', fields: { ...ALL_FIELDS, ci_status: false } });
    await screen.findByText(samplePRs[0].title);
    expect(screen.queryByText('Pass')).not.toBeInTheDocument();
    expect(screen.queryByText('Fail')).not.toBeInTheDocument();
  });

  it('hides diff stats when diff_stats display field is off', async () => {
    renderView({ layout: 'a', fields: { ...ALL_FIELDS, diff_stats: false } });
    await screen.findByText(samplePRs[0].title);
    expect(screen.queryByText('+214')).not.toBeInTheDocument();
  });

  it('hides the target branch when target_branch display field is off', async () => {
    renderView({ layout: 'c', fields: { ...ALL_FIELDS, target_branch: false } });
    await screen.findByText(samplePRs[0].title);
    expect(screen.queryByText(/→ main/)).not.toBeInTheDocument();
  });

  it('shows the body snippet in Option B only when expanded view is on', async () => {
    const { unmount } = renderView({ layout: 'b', expanded: false });
    await screen.findByText(samplePRs[0].title);
    expect(screen.queryByText(samplePRs[0].bodySnippet)).not.toBeInTheDocument();
    unmount();

    renderView({ layout: 'b', expanded: true });
    expect(await screen.findByText(samplePRs[0].bodySnippet)).toBeInTheDocument();
  });

  it('falls back to the current layout when pr_layout is missing', async () => {
    apiMock.getConfig.mockResolvedValue({ pr_display: ALL_FIELDS });
    apiMock.listAssignedPRs.mockResolvedValue({ prs: samplePRs, trackedRepos: [] });
    render(
      <ShellProvider>
        <PullRequestsView />
      </ShellProvider>,
    );
    // Current layout shows the CI status as a dot (title attr), not a labeled pill.
    expect(await screen.findByText(samplePRs[0].title)).toBeInTheDocument();
    expect(screen.queryByText('CI Passing')).not.toBeInTheDocument();
    expect(screen.queryByText('Pass')).not.toBeInTheDocument();
  });

  it('renders each PR as a selectable row', async () => {
    renderView({ layout: 'a' });
    const checkbox = await screen.findByLabelText(`Select ${samplePRs[0].title}`);
    expect(checkbox).toBeInTheDocument();
  });

  it.each<[PRLayout]>([['current'], ['a'], ['b'], ['c']])(
    'exposes toggle pressed state in the %s layout',
    async (layout) => {
      renderView({ layout });
      const toggle = await screen.findByRole('button', { name: `Toggle selection for PR #${samplePRs[0].number}` });
      expect(toggle).toHaveAttribute('aria-pressed', 'false');

      fireEvent.click(toggle);
      expect(toggle).toHaveAttribute('aria-pressed', 'true');
    },
  );

  it('groups PRs under their repository with a count', async () => {
    renderView({ layout: 'current' });
    const repoLabel = await screen.findByText('duplicateguid/repo-warden');
    const group = repoLabel.parentElement as HTMLElement;
    expect(within(group).getByText('(3)')).toBeInTheDocument();
  });

  it('runs a bulk approve and toasts success when every PR succeeds', async () => {
    apiMock.bulkPRAction.mockResolvedValue({
      results: [{ repo: 'duplicateguid/repo-warden', number: 482, ok: true }],
    });
    renderView({ layout: 'a' });
    await screen.findByText(samplePRs[0].title);

    fireEvent.click(screen.getByRole('button', { name: `Toggle selection for PR #${samplePRs[0].number}` }));
    fireEvent.click(await screen.findByRole('button', { name: /Approve \(1\)/ }));

    expect(apiMock.bulkPRAction).toHaveBeenCalledWith('auto-approve', [
      { repo: 'duplicateguid/repo-warden', number: 482 },
    ]);
    await waitFor(() => expect(toastMock.success).toHaveBeenCalledWith('Approved 1 PR'));
  });

  it('toasts a partial warning when some bulk PR actions fail', async () => {
    apiMock.bulkPRAction.mockResolvedValue({
      results: [
        { repo: 'duplicateguid/repo-warden', number: 482, ok: true },
        { repo: 'duplicateguid/repo-warden', number: 479, ok: false, error: 'merge conflict' },
      ],
    });
    renderView({ layout: 'a' });
    await screen.findByText(samplePRs[0].title);

    fireEvent.click(screen.getByRole('button', { name: `Toggle selection for PR #${samplePRs[0].number}` }));
    fireEvent.click(screen.getByRole('button', { name: `Toggle selection for PR #${samplePRs[1].number}` }));
    fireEvent.click(await screen.findByRole('button', { name: /Auto-merge \(2\)/ }));

    expect(apiMock.bulkPRAction).toHaveBeenCalledWith('auto-complete', expect.any(Array));
    await waitFor(() => expect(toastMock.warning).toHaveBeenCalledWith('1 succeeded, 1 failed'));
  });
});

describe('isDependabotPR', () => {
  const base = samplePRs[0];

  it.each<[string, string, boolean]>([
    ['dependabot[bot]', 'dependabot/npm_and_yarn/vite-8.0.16', true],
    ['app/dependabot', 'some-branch', true],
    ['someone', 'Dependabot/go_modules/x', true],
    ['renovate[bot]', 'renovate/vite-8.x', false],
    ['someone', 'feature/dependabot-config', false],
  ])('author %s on %s -> %s', (author, headBranch, expected) => {
    expect(isDependabotPR({ ...base, author, headBranch })).toBe(expected);
  });
});

describe('Dependabot only filter', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  const passingBump: SearchPRInfo = { ...samplePRs[2], number: 480, title: 'chore(deps): bump react from 19.1.0 to 19.1.1', checkStatus: 'pass', url: 'https://example.com/480' };

  it('is not offered when Dependabot has no open pull request', async () => {
    renderView({ prs: samplePRs.slice(0, 2) });
    await screen.findByText(samplePRs[0].title);

    expect(screen.queryByRole('button', { name: /Dependabot only/ })).not.toBeInTheDocument();
  });

  it('shows only Dependabot pull requests and selects the passing ones for the bulk actions', async () => {
    renderView({ prs: [...samplePRs, passingBump] });
    fireEvent.click(await screen.findByRole('button', { name: /Dependabot only/ }));

    expect(screen.queryByText(samplePRs[0].title)).not.toBeInTheDocument();
    expect(screen.getByText(samplePRs[2].title)).toBeInTheDocument();
    expect(screen.getByText(passingBump.title)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Approve \(1\)/ })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Auto-merge \(1\)/ })).toBeInTheDocument();
  });

  it('clears the selection when switched off again', async () => {
    renderView({ prs: [...samplePRs, passingBump] });
    const toggle = await screen.findByRole('button', { name: /Dependabot only/ });
    fireEvent.click(toggle);
    fireEvent.click(toggle);

    expect(screen.getByText(samplePRs[0].title)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Approve \(/ })).not.toBeInTheDocument();
  });
});
