import { render as renderBare, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactElement } from 'react';
import { MemoryRouter } from 'react-router';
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

/** The tab reads its first window from the address. */
const render = (ui: ReactElement, address = '/') => renderBare(<MemoryRouter initialEntries={[address]}>{ui}</MemoryRouter>);

function respond(overrides: Partial<GolemStatsResponse> = {}) {
  const summary = { achievements: GOLEM_ACHIEVEMENTS } as GolemStatsResponse['summary'];
  apiMock.getGolemStats.mockResolvedValue({ available: true, summary, golem: GOLEM, ...overrides });
}

const period = () => within(screen.getByRole('group', { name: 'Period' }));

describe('RepoAchievementsTab', () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it('shows the achievements of the repository over 30 days, compactly', async () => {
    respond();
    render(<RepoAchievementsTab repoId={REPO_ID} />);

    expect(screen.getByText('Loading…')).toBeInTheDocument();
    expect(await screen.findByText('last 30 days')).toBeInTheDocument();
    expect(apiMock.getGolemStats).toHaveBeenCalledWith(REPO_ID, 30);
    expect(await screen.findByRole('list', { name: 'Earned' })).toBeInTheDocument();
    expect(screen.queryByRole('complementary')).not.toBeInTheDocument();
    expect(period().getByRole('button', { pressed: true })).toHaveTextContent('30d');
  });

  it.each([
    { label: '7d', days: 7, text: 'last 7 days' },
    { label: 'All', days: 0, text: 'all time' },
  ])('asks again over $label', async ({ label, days, text }) => {
    respond();
    render(<RepoAchievementsTab repoId={REPO_ID} />);
    await screen.findByText('last 30 days');

    await userEvent.click(period().getByRole('button', { name: label }));

    expect(await screen.findByText(text)).toBeInTheDocument();
    expect(apiMock.getGolemStats).toHaveBeenLastCalledWith(REPO_ID, days);
  });

  it.each([
    { address: '/?tab=achievements&days=7', days: 7 },
    { address: '/?tab=achievements&days=0', days: 0 },
    { address: '/?tab=achievements&days=soon', days: 30 },
  ])('starts over the window of $address', async ({ address, days }) => {
    respond();
    render(<RepoAchievementsTab repoId={REPO_ID} />, address);
    await screen.findByRole('list', { name: 'Earned' });
    expect(apiMock.getGolemStats).toHaveBeenCalledWith(REPO_ID, days);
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

    await waitFor(() => expect(screen.getByRole('list', { name: 'Earned' })).toBeInTheDocument());
  });
});
