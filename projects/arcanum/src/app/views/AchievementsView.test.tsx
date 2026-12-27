import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, useLocation } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { GolemAchievement, GolemStatsResponse } from '../api/client';

const apiMock = vi.hoisted(() => ({ getGolemStats: vi.fn() }));
const topbar = vi.hoisted(() => vi.fn());
vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('../shell/ShellContext', () => ({ useTopbar: topbar }));
vi.mock('../skins/useSkin', async () => {
  const { SKINS } = await import('../skins/registry');
  return { useSkin: () => SKINS.tarot };
});

import { GOLEM, GOLEM_ACHIEVEMENTS } from '../skins/golemFixture';
import { AchievementsView, type AchievementsRepo } from './AchievementsView';

const REPOS: AchievementsRepo[] = [
  { id: 'plain', name: 'plain-repo', hasGolem: false },
  { id: 'warden', name: 'repo-warden', hasGolem: true },
  { id: 'golem', name: 'golem', hasGolem: true },
];
const OWN: GolemAchievement[] = [
  { id: 'ten-in-a-row', title: 'Ten in a row', description: 'ten passing runs', earned: false, progress: 0.9, detail: 'best 9' },
  { id: 'quick-fix', title: 'Quick fix', description: 'back to passing', earned: true, progress: 1 },
  { id: 'golem-keeper', title: 'Golem keeper', description: 'a run on a new version', earned: false, progress: 0 },
];

function respond(achievements: GolemAchievement[], overrides: Partial<GolemStatsResponse> = {}) {
  const summary = { achievements } as GolemStatsResponse['summary'];
  apiMock.getGolemStats.mockResolvedValue({ available: true, summary, ...overrides });
}

function Where() {
  const { search } = useLocation();
  return <output data-testid="search">{search}</output>;
}

function renderAt(path: string, repos: AchievementsRepo[] = REPOS) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AchievementsView repos={repos} />
      <Where />
    </MemoryRouter>,
  );
}

const pressed = (group: string) =>
  within(screen.getByRole('group', { name: group })).getAllByRole('button', { pressed: true }).map((button) => button.textContent);

describe('AchievementsView', () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it('shows the achievements of the repository and window in the link, as badges under Tarot too', async () => {
    respond(GOLEM_ACHIEVEMENTS, { golem: GOLEM });
    renderAt('/achievements?repo=golem&days=7');

    expect(await screen.findByText('last 7 days')).toBeInTheDocument();
    expect(apiMock.getGolemStats).toHaveBeenCalledWith('golem', 7);
    expect(pressed('Repository')).toEqual(['golem']);
    expect(pressed('Period')).toEqual(['7d']);
    expect(within(await screen.findByRole('list', { name: 'Runs' })).getAllByRole('listitem')).toHaveLength(2);
    expect(screen.getByRole('img', { name: '2 of 3 earned, 66%' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'plain-repo' })).not.toBeInTheDocument();
    expect(topbar).toHaveBeenLastCalledWith({ subtitle: 'golem', showSearch: false });
  });

  it.each([
    { name: 'no repository is named', path: '/achievements' },
    { name: 'the one named is not built with golem', path: '/achievements?repo=plain&days=soon' },
  ])('starts with the first golem repository over 30 days when $name', async ({ path }) => {
    respond(OWN);
    renderAt(path);

    await waitFor(() => expect(apiMock.getGolemStats).toHaveBeenCalledWith('warden', 30));
    expect(pressed('Repository')).toEqual(['repo-warden']);
    expect(pressed('Period')).toEqual(['30d']);
  });

  it('shows the three Arcanum works out, with stars, when golem did not answer', async () => {
    respond(OWN);
    const { container } = renderAt('/achievements?repo=warden');

    expect(await screen.findByText(/^last 30 days · worked out by Arcanum/)).toBeInTheDocument();
    expect(within(await screen.findByRole('list', { name: 'Achievements' })).getAllByRole('button')).toHaveLength(3);
    expect(screen.getByRole('img', { name: '1 of 3 earned, 33%' })).toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'Latest' })).not.toBeInTheDocument();
    expect(container.querySelector('img')).toBeNull();
    expect(container.querySelectorAll('li button svg').length).toBeGreaterThanOrEqual(3);
  });

  it('keeps the badge picked in the address, beside the repository', async () => {
    respond(OWN);
    renderAt('/achievements?repo=warden&badge=golem-keeper');
    const detail = await screen.findByRole('complementary');
    expect(detail).toHaveAccessibleName('About Golem keeper');

    await userEvent.click(within(screen.getByRole('list', { name: 'Achievements' })).getByRole('button', { name: /Quick fix/ }));

    expect(screen.getByRole('complementary')).toHaveAccessibleName('About Quick fix');
    expect(screen.getByTestId('search')).toHaveTextContent('?repo=warden&badge=quick-fix');
  });

  it('keeps the choice of repository and window in the address', async () => {
    respond(OWN);
    renderAt('/achievements');
    await screen.findByRole('img', { name: /1 of 3 earned/ });

    await userEvent.click(screen.getByRole('button', { name: 'golem' }));
    await userEvent.click(screen.getByRole('button', { name: 'All' }));

    await waitFor(() => expect(apiMock.getGolemStats).toHaveBeenLastCalledWith('golem', 0));
    expect(screen.getByTestId('search')).toHaveTextContent('?repo=golem&days=0');
    expect(await screen.findByText(/^all time/)).toBeInTheDocument();
  });

  it('says so when no tracked repository is built with golem', () => {
    renderAt('/achievements', [REPOS[0]]);
    expect(screen.getByText('No tracked repository is built with golem.')).toBeInTheDocument();
    expect(apiMock.getGolemStats).not.toHaveBeenCalled();
  });

  it('says so when golem saved nothing for the repository', async () => {
    respond(OWN, { available: false });
    renderAt('/achievements');
    expect(await screen.findByText(/has not saved any runs or security scans/)).toBeInTheDocument();
    expect(screen.queryByRole('listitem')).not.toBeInTheDocument();
  });

  it('says so when the achievements cannot be read, and tries again', async () => {
    apiMock.getGolemStats.mockRejectedValueOnce(new Error('boom'));
    renderAt('/achievements');
    expect(screen.getByText('Loading…')).toBeInTheDocument();
    expect(await screen.findByText(/Could not read the achievements\./)).toBeInTheDocument();

    respond(OWN);
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('img', { name: /1 of 3 earned/ })).toBeInTheDocument();
  });
});
