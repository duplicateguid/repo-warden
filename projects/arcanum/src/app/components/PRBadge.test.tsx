import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { PRBadge } from './PRBadge';
import { PRBadgesContext } from '../context/PRBadgesContext';
import type { PRBadges, PRInfo } from '../api/client';

vi.mock('../api/client', () => ({
  api: { getRepoPR: vi.fn() },
}));

import { api } from '../api/client';

const mockedGetRepoPR = vi.mocked(api.getRepoPR);

function makePR(overrides: Partial<PRInfo> = {}): PRInfo {
  return {
    number: 42,
    title: 'Add widgets',
    state: 'OPEN',
    url: 'https://example.test/pr/42',
    reviewDecision: 'APPROVED',
    checkStatus: 'pass',
    headBranch: 'feature',
    isDraft: false,
    createdAt: new Date().toISOString(),
    additions: 10,
    deletions: 2,
    baseBranch: 'main',
    ...overrides,
  };
}

describe('PRBadge', () => {
  beforeEach(() => {
    mockedGetRepoPR.mockReset();
  });

  it('renders nothing and skips fetching for non-GitHub repos', () => {
    const { container } = render(<PRBadge repoId="r1" isGitHub={false} />);
    expect(container).toBeEmptyDOMElement();
    expect(mockedGetRepoPR).not.toHaveBeenCalled();
  });

  it('fetches and renders the PR for a GitHub repo', async () => {
    mockedGetRepoPR.mockResolvedValue({ pr: makePR() });
    const onPRLoaded = vi.fn();
    render(<PRBadge repoId="r1" isGitHub branch="feature" onPRLoaded={onPRLoaded} />);

    await waitFor(() => expect(screen.getByText('#42')).toBeInTheDocument());
    expect(mockedGetRepoPR).toHaveBeenCalledWith('r1', 'feature');
    expect(onPRLoaded).toHaveBeenCalledWith('r1', expect.objectContaining({ number: 42 }));
  });

  it('hides itself when there is no PR and hideWhenEmpty is set', async () => {
    mockedGetRepoPR.mockResolvedValue({ pr: null });
    const { container } = render(<PRBadge repoId="r1" isGitHub hideWhenEmpty />);
    await waitFor(() => expect(mockedGetRepoPR).toHaveBeenCalled());
    await waitFor(() => expect(container).toBeEmptyDOMElement());
  });

  const withBadges = (badges: PRBadges | undefined, onPRLoaded = vi.fn()) => (
    <PRBadgesContext.Provider value={badges}>
      <PRBadge repoId="r1" isGitHub branch="feature" onPRLoaded={onPRLoaded} />
    </PRBadgesContext.Provider>
  );

  it('asks for nothing while the badges are awaited', () => {
    render(withBadges(undefined));
    expect(mockedGetRepoPR).not.toHaveBeenCalled();
  });

  it.each([
    { name: 'a pull request', pr: makePR(), shown: true },
    { name: 'none', pr: null, shown: false },
  ])('takes $name from the badges without asking', ({ pr, shown }) => {
    const onPRLoaded = vi.fn();
    render(withBadges({ r1: { branch: 'feature', pr } }, onPRLoaded));
    expect(screen.queryByText('#42') !== null).toBe(shown);
    expect(onPRLoaded).toHaveBeenCalledWith('r1', pr);
    expect(mockedGetRepoPR).not.toHaveBeenCalled();
  });

  it.each([
    { name: 'the repository is not among them', badges: {} as PRBadges },
    { name: 'they are for another branch', badges: { r1: { branch: 'main', pr: null } } },
  ])('asks for its own when $name', async ({ badges }) => {
    mockedGetRepoPR.mockResolvedValue({ pr: makePR() });
    render(withBadges(badges));
    await waitFor(() => expect(screen.getByText('#42')).toBeInTheDocument());
    expect(mockedGetRepoPR).toHaveBeenCalledWith('r1', 'feature');
  });

  it('follows the badges when they are loaded again', () => {
    const { rerender } = render(withBadges({ r1: { branch: 'feature', pr: null } }));
    rerender(withBadges({ r1: { branch: 'feature', pr: makePR() } }));
    expect(screen.getByText('#42')).toBeInTheDocument();
  });

  it('stays empty when its own request fails', async () => {
    mockedGetRepoPR.mockRejectedValue(new Error('down'));
    render(withBadges({}));
    await waitFor(() => expect(screen.getByText('—')).toBeInTheDocument());
  });
});
