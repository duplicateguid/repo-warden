import { describe, it, expect, vi, afterEach, beforeEach } from 'vitest';
import { act, renderHook, waitFor } from '@testing-library/react';
import { RETRY_BASE_MS, RETRY_MAX_MS, SessionProvider, useSession } from './SessionContext';
import { RETRY_POLL_MS, useSessionOutput } from '../hooks/useSessionOutput';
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

  it('keeps one copy of an entry that the loaded history already has', async () => {
    getRecentSession.mockResolvedValueOnce(session('repo-dup', [entry('1'), entry('2')]));
    const { result } = renderHook(() => useSession('repo-dup'), { wrapper });
    await act(async () => {
      await result.current.loadSession();
    });

    act(() => result.current.appendEntry(entry('2')));

    expect(result.current.session?.entries.map(e => e.id)).toEqual(['1', '2']);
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

  it('keeps its functions stable while a session loads', async () => {
    getRecentSession.mockResolvedValueOnce(session('repo-stable'));
    const { result } = renderHook(() => useSession('repo-stable'), { wrapper });
    const { loadSession, loadFullSession, appendEntry, clearSession: clear } = result.current;

    await act(async () => {
      await result.current.loadSession();
    });

    expect(result.current.session?.repo_id).toBe('repo-stable');
    expect(result.current.loadSession).toBe(loadSession);
    expect(result.current.loadFullSession).toBe(loadFullSession);
    expect(result.current.appendEntry).toBe(appendEntry);
    expect(result.current.clearSession).toBe(clear);
  });

  describe('when the session endpoint fails', () => {
    beforeEach(() => {
      vi.useFakeTimers();
      getRecentSession.mockRejectedValue(new Error('down'));
    });

    afterEach(() => {
      vi.useRealTimers();
    });

    const elapse = (ms: number) => act(async () => {
      await vi.advanceTimersByTimeAsync(ms);
    });

    const load = (result: { current: ReturnType<typeof useSession> }, force?: boolean) =>
      act(async () => {
        await result.current.loadSession(force);
      });

    const renderPanel = (repoID: string) =>
      renderHook(() => useSessionOutput({ repoId: repoID, tabName: 'terminal' }), { wrapper });

    it('does not re-request it from a mounted output panel before the wait is over', async () => {
      renderPanel('repo-down');

      await elapse(RETRY_BASE_MS - 1);

      expect(getRecentSession).toHaveBeenCalledTimes(1);
    });

    it('doubles the wait after each failure, up to the maximum', async () => {
      const { result } = renderHook(() => useSession('repo-backoff'), { wrapper });
      const waits = [1, 2, 4, 8, 16, 32].map((factor) => RETRY_BASE_MS * factor);
      await load(result);

      for (const [index, wait] of [...waits, RETRY_MAX_MS, RETRY_MAX_MS].entries()) {
        await elapse(wait - 1);
        await load(result);
        expect(getRecentSession).toHaveBeenCalledTimes(index + 1);
        await elapse(1);
        await load(result);
        expect(getRecentSession).toHaveBeenCalledTimes(index + 2);
      }
    });

    it('lets a forced refresh through, and starts over after a success', async () => {
      const { result } = renderHook(() => useSession('repo-forced'), { wrapper });
      await load(result);
      getRecentSession.mockResolvedValueOnce(session('repo-forced'));

      await load(result, true);
      expect(result.current.session?.repo_id).toBe('repo-forced');
      expect(getRecentSession).toHaveBeenCalledTimes(2);

      await load(result, true);
      await load(result);
      expect(getRecentSession).toHaveBeenCalledTimes(3);
    });

    it('retries from a mounted panel and seeds its output when a load succeeds', async () => {
      const { result } = renderPanel('repo-recovers');
      await elapse(0);
      expect(result.current.output).toEqual([]);
      getRecentSession.mockResolvedValue(session('repo-recovers'));

      await elapse(RETRY_BASE_MS);

      expect(getRecentSession).toHaveBeenCalledTimes(2);
      expect(result.current.output.map((line) => line.text)).toContain('out-1');
      await elapse(RETRY_MAX_MS);
      expect(getRecentSession).toHaveBeenCalledTimes(2);
    });

    it('sends one request per wait for two panels on the same repository', async () => {
      renderHook(
        () => {
          useSessionOutput({ repoId: 'repo-shared', tabName: 'terminal' });
          useSessionOutput({ repoId: 'repo-shared', tabName: 'golem' });
        },
        { wrapper },
      );
      await elapse(0);
      expect(getRecentSession).toHaveBeenCalledTimes(1);

      await elapse(RETRY_BASE_MS);

      expect(getRecentSession).toHaveBeenCalledTimes(2);
    });

    it('waits to retry until a running command has finished', async () => {
      const { result } = renderPanel('repo-running');
      await elapse(0);
      act(() => {
        result.current.setRunning(true);
      });

      await elapse(RETRY_MAX_MS);
      expect(getRecentSession).toHaveBeenCalledTimes(1);

      act(() => {
        result.current.setRunning(false);
      });
      await elapse(RETRY_POLL_MS);
      expect(getRecentSession).toHaveBeenCalledTimes(2);
    });

    it('stops retrying once the session is cleared', async () => {
      const { result } = renderPanel('repo-cleared');
      await elapse(0);

      await act(async () => {
        await result.current.handleClear();
      });
      await elapse(RETRY_MAX_MS);

      expect(getRecentSession).toHaveBeenCalledTimes(1);
    });
  });

  it('requires consumers to be wrapped in SessionProvider', () => {
    expect(() => renderHook(() => useSession('repo-a'))).toThrow(
      'useSession must be used within SessionProvider',
    );
  });
});
