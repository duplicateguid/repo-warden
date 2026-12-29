import { useContext } from 'react';
import { act, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { PRBadgesContext, PRBadgesProvider } from './PRBadgesContext';
import { api, type PRBadges } from '../api/client';
import { useLiveRefresh } from '../hooks/useLiveRefresh';

vi.mock('../api/client', () => ({ api: { listPRBadges: vi.fn() } }));
vi.mock('../hooks/useLiveRefresh', () => ({ useLiveRefresh: vi.fn() }));

const mockedList = vi.mocked(api.listPRBadges);
const badgesOf = (branch: string): PRBadges => ({ r1: { branch, pr: null } });

function Probe() {
  const badges = useContext(PRBadgesContext);
  return <output>{badges ? JSON.stringify(badges) : 'awaited'}</output>;
}

function renderProvider() {
  render(<PRBadgesProvider><Probe /></PRBadgesProvider>);
  return screen.getByRole('status');
}

/** What the provider last asked useLiveRefresh to run. */
const liveReload = () => vi.mocked(useLiveRefresh).mock.lastCall!;

describe('PRBadgesProvider', () => {
  beforeEach(() => {
    mockedList.mockReset();
    vi.mocked(useLiveRefresh).mockReset();
  });

  it('gives no badges outside a provider', () => {
    render(<Probe />);
    expect(screen.getByRole('status')).toHaveTextContent('{}');
    expect(mockedList).not.toHaveBeenCalled();
  });

  it('is awaited, then holds what one request answered', async () => {
    mockedList.mockResolvedValue({ badges: badgesOf('main') });
    const shown = renderProvider();
    expect(shown).toHaveTextContent('awaited');
    await waitFor(() => expect(shown).toHaveTextContent('"branch":"main"'));
    expect(mockedList).toHaveBeenCalledTimes(1);
  });

  it('holds no badges when the request fails', async () => {
    mockedList.mockRejectedValue(new Error('down'));
    const shown = renderProvider();
    await waitFor(() => expect(shown).toHaveTextContent('{}'));
  });

  it('loads again when the pull requests or repositories are refreshed', async () => {
    mockedList.mockResolvedValueOnce({ badges: badgesOf('main') });
    mockedList.mockResolvedValueOnce({ badges: badgesOf('next') });
    const shown = renderProvider();
    await waitFor(() => expect(shown).toHaveTextContent('"branch":"main"'));

    const [events, reload, options] = liveReload();
    expect(events).toEqual(['refresh.pr.complete', 'refresh.complete']);
    expect(options).toEqual({ visibilityGated: true });
    act(() => reload(null));

    await waitFor(() => expect(shown).toHaveTextContent('"branch":"next"'));
  });

  it('does not let a slow answer replace a later one', async () => {
    let answerFirst: (value: { badges: PRBadges }) => void = () => {};
    mockedList.mockReturnValueOnce(new Promise((resolve) => { answerFirst = resolve; }));
    mockedList.mockResolvedValueOnce({ badges: badgesOf('later') });
    const shown = renderProvider();

    act(() => liveReload()[1](null));
    await waitFor(() => expect(shown).toHaveTextContent('"branch":"later"'));
    await act(async () => answerFirst({ badges: badgesOf('first') }));

    expect(shown).toHaveTextContent('"branch":"later"');
  });
});
