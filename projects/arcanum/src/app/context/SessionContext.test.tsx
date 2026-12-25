import { describe, it, expect, vi, beforeEach } from 'vitest';
import { act, renderHook, waitFor } from '@testing-library/react';
import { SessionProvider, useSession } from './SessionContext';
import type { RepoSession, SessionEntry } from '../api/client';

const getRecentSession = vi.fn();
const getSession = vi.fn();
const clearSession = vi.fn();

vi.mock('../api/client', () => ({
  api: {
    getRecentSession: (repoID: string) => getRecentSession(repoID),
    getSession: (repoID: string) => getSession(repoID),
    clearSession: (repoID: string) => clearSession(repoID),
  },
}));

const wrapper = ({ children }: Readonly<{ children: React.ReactNode }>) => (
  <SessionProvider>{children}</SessionProvider>
);

function entry(id: string, command = `cmd-${id}`): SessionEntry {
  return {
    id,
    timestamp: `2026-06-30T21:0${id}:00.000Z`,
    tab: 'terminal',
    command,
    output: [{ text: `out-${id}`, stream: 'stdout' }],
    exit_code: 0,
    duration: '1ms',
    source: 'manual',
  };
}

function session(repoID: string, entries: SessionEntry[] = [entry('1')]): RepoSession {
  return {
    repo_path: `/repos/${repoID}`,
    repo_id: repoID,
    entries,
    updated_at: '2026-06-30T21:00:00.000Z',
  };
}

describe('SessionContext', () => {
  beforeEach(() => {
    getRecentSession.mockReset();
    getSession.mockReset();
    clearSession.mockReset();
    clearSession.mockResolvedValue({ status: 'ok' });
  });

  it('loads recent sessions, exposes cached state, and supports force refresh', async () => {
    getRecentSession.mockResolvedValueOnce(session('repo-a'));
    const { result } = renderHook(() => useSession('repo-a'), { wrapper });

    expect(result.current.session).toBeUndefined();

    await act(async () => {
      await result.current.loadSession();
    });

    await waitFor(() => expect(result.current.session?.entries).toHaveLength(1));
    expect(result.current.isLoading).toBe(false);
    expect(getRecentSession).toHaveBeenCalledTimes(1);

    await act(async () => {
      await result.current.loadSession();
    });
    expect(getRecentSession).toHaveBeenCalledTimes(1);

    getRecentSession.mockResolvedValueOnce(session('repo-a', [entry('2')]));
    await act(async () => {
      await result.current.loadSession(true);
    });

    await waitFor(() => expect(result.current.session?.entries[0].id).toBe('2'));
    expect(getRecentSession).toHaveBeenCalledTimes(2);
  });

  it('tracks in-flight loads and ignores duplicate requests for the same repo', async () => {
    let resolveSession: (value: RepoSession) => void = () => {};
    const pending = new Promise<RepoSession>((resolve) => {
      resolveSession = resolve;
    });
    getRecentSession.mockReturnValue(pending);
    const { result } = renderHook(() => useSession('repo-loading'), { wrapper });

    let firstLoad: Promise<void> = Promise.resolve();
    act(() => {
      firstLoad = result.current.loadSession();
    });

    await waitFor(() => expect(result.current.isLoading).toBe(true));

    await act(async () => {
      await result.current.loadSession();
    });
    expect(getRecentSession).toHaveBeenCalledTimes(1);

    await act(async () => {
      resolveSession(session('repo-loading'));
      await firstLoad;
    });

    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(result.current.session?.repo_id).toBe('repo-loading');
  });

  it('clears loading state when recent or full session requests fail', async () => {
    getRecentSession.mockRejectedValueOnce(new Error('recent failed'));
    getSession.mockRejectedValueOnce(new Error('full failed'));
    const { result } = renderHook(() => useSession('repo-errors'), { wrapper });

    await act(async () => {
      await result.current.loadSession(true);
    });
    expect(result.current.session).toBeUndefined();
    expect(result.current.isLoading).toBe(false);

    await act(async () => {
      await result.current.loadFullSession();
    });
    expect(result.current.session).toBeUndefined();
    expect(result.current.isLoading).toBe(false);
  });

  it('loads full history, appends entries, and clears sessions even when the backend delete fails', async () => {
    getSession.mockResolvedValueOnce({
      ...session('repo-history'),
      entries: undefined,
    } as unknown as RepoSession);
    clearSession.mockRejectedValueOnce(new Error('delete failed'));
    const { result } = renderHook(() => useSession('repo-history'), { wrapper });

    await act(async () => {
      result.current.appendEntry(entry('ignored'));
      await result.current.loadFullSession();
    });

    await waitFor(() => expect(result.current.session?.repo_path).toBe('/repos/repo-history'));

    await act(async () => {
      result.current.appendEntry(entry('3', 'npm test'));
    });

    expect(result.current.session?.entries).toHaveLength(1);
    expect(result.current.session?.entries[0].command).toBe('npm test');

    await act(async () => {
      await result.current.clearSession();
    });

    expect(clearSession).toHaveBeenCalledWith('repo-history');
    expect(result.current.session).toMatchObject({
      repo_id: 'repo-history',
      repo_path: '/repos/repo-history',
      entries: [],
    });
  });

  it('creates an empty cleared session for repos that were never loaded', async () => {
    const { result } = renderHook(() => useSession('repo-empty'), { wrapper });

    await act(async () => {
      await result.current.clearSession();
    });

    expect(result.current.session).toMatchObject({
      repo_id: 'repo-empty',
      repo_path: '',
      entries: [],
    });
  });

  it('requires consumers to be wrapped in SessionProvider', () => {
    expect(() => renderHook(() => useSession('repo-a'))).toThrow(
      'useSession must be used within SessionProvider',
    );
  });
});
