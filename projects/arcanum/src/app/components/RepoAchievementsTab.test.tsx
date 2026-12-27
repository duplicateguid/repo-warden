import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { GolemStatsResponse } from '../api/client';

const apiMock = vi.hoisted(() => ({ getGolemStats: vi.fn() }));
vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('../skins/useSkin', async () => {
  const { SKINS } = await import('../skins/registry');
  return { useSkin: () => SKINS.ledger };
});

import { GOLEM, GOLEM_ACHIEVEMENTS } from '../skins/golemFixture';
import { RepoAchievementsTab } from './RepoAchievementsTab';

const REPO_ID = 'repo-1';

function respond(overrides: Partial<GolemStatsResponse> = {}) {
  const summary = { achievements: GOLEM_ACHIEVEMENTS } as GolemStatsResponse['summary'];
  apiMock.getGolemStats.mockResolvedValue({ available: true, summary, golem: GOLEM, ...overrides });
}

const period = () => within(screen.getByRole('group', { name: 'Period' }));

describe('RepoAchievementsTab', () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it('counts and lists the achievements of the repository over 30 days', async () => {
    respond();
    render(<RepoAchievementsTab repoId={REPO_ID} />);

    expect(screen.getByText('Loading…')).toBeInTheDocument();
    expect(await screen.findByText('2 of 3 earned · last 30 days')).toBeInTheDocument();
    expect(apiMock.getGolemStats).toHaveBeenCalledWith(REPO_ID, 30);
    expect(await screen.findByRole('list', { name: 'Runs' })).toBeInTheDocument();
    expect(period().getByRole('button', { pressed: true })).toHaveTextContent('30d');
  });

  it.each([
    { label: '7d', days: 7, text: '2 of 3 earned · last 7 days' },
    { label: 'All', days: 0, text: '2 of 3 earned · all time' },
  ])('asks again over $label', async ({ label, days, text }) => {
    respond();
    render(<RepoAchievementsTab repoId={REPO_ID} />);
    await screen.findByText(/2 of 3 earned/);

    await userEvent.click(period().getByRole('button', { name: label }));

    expect(await screen.findByText(text)).toBeInTheDocument();
    expect(apiMock.getGolemStats).toHaveBeenLastCalledWith(REPO_ID, days);
  });

  it('says when Arcanum worked them out itself', async () => {
    respond({ golem: undefined });
    render(<RepoAchievementsTab repoId={REPO_ID} />);
    expect(await screen.findByText(/worked out by Arcanum/)).toBeInTheDocument();
  });

  it('says so when golem saved nothing', async () => {
    respond({ available: false });
    render(<RepoAchievementsTab repoId={REPO_ID} />);
    expect(await screen.findByText(/has not saved any runs or security scans/)).toBeInTheDocument();
    expect(screen.queryByRole('list')).not.toBeInTheDocument();
  });

  it('offers another try when they cannot be read', async () => {
    apiMock.getGolemStats.mockRejectedValueOnce(new Error('boom'));
    render(<RepoAchievementsTab repoId={REPO_ID} />);
    expect(await screen.findByText(/Could not read the achievements\./)).toBeInTheDocument();

    respond();
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));

    await waitFor(() => expect(screen.getByText(/2 of 3 earned/)).toBeInTheDocument());
  });
});
