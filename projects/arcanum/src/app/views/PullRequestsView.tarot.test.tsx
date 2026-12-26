import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import { ShellProvider } from '../shell/ShellContext';
import { FIXTURE_PR } from '../skins/fixturePR';
import { PullRequestsView } from './PullRequestsView';

const apiMock = vi.hoisted(() => ({
  listAssignedPRs: vi.fn(),
  getConfig: vi.fn(),
  updateConfig: vi.fn(),
}));

vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('../api/notifications', () => ({ subscribeToNotificationMessages: () => () => {} }));

describe('PullRequestsView under the default skin', () => {
  it('draws the row list', async () => {
    apiMock.getConfig.mockResolvedValue({});
    apiMock.listAssignedPRs.mockResolvedValue({ prs: [FIXTURE_PR], trackedRepos: [] });

    render(
      <ShellProvider>
        <PullRequestsView />
      </ShellProvider>,
    );

    expect(await screen.findByRole('rowgroup', { name: 'Mine' })).toHaveTextContent(FIXTURE_PR.title);
  });
});
