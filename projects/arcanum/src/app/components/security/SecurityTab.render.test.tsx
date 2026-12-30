import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { api, type FixStatusHandlers } from '../../api/client';
import type { Repository } from '../RepoCard';
import {
  applyFailedResume,
  finalizeFixStep,
  finalizeSteps,
  markStepsForFailedResume,
} from './securityFixSteps';
import { REBUILD_SBOMS_LABEL, REBUILD_SBOMS_STORAGE_KEY } from './securityScan';
import { SecurityTab } from './SecurityTab';
import type { FixProgress, ScanResult, Severity, Vulnerability } from './types';
import type { NotificationData } from '../../lib/notification-types';

vi.mock('../../api/client', async (importOriginal) => ({
  ApiError: (await importOriginal<typeof import('../../api/client')>()).ApiError,
  api: {
    getSecurityResults: vi.fn(),
    getSecurityStatus: vi.fn(),
    getSecurityFixState: vi.fn(),
    triggerSecurityScan: vi.fn(),
    triggerSecurityFix: vi.fn(),
    streamSecurityFixStatus: vi.fn(() => () => {}),
    clearSecurityFixState: vi.fn(),
    cancelSecurityFix: vi.fn(),
  },
}));

vi.mock('../../hooks/useLiveRefresh', () => ({
  useLiveRefresh: vi.fn(),
}));

// jsdom in this project doesn't expose localStorage by default; the rebuild-SBOMs
// toggle reads/writes it, so provide a minimal in-memory stub.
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

const { useLiveRefresh } = await import('../../hooks/useLiveRefresh');

const repo: Repository = {
  id: 'repo-1',
  name: 'acme',
  path: '/workspace/acme',
  branch: 'main',
  status: 'clean',
  lastCommit: 'abc123',
  lastPull: '2026-06-30T00:00:00Z',
  ahead: 0,
  behind: 0,
  uncommittedChanges: 0,
  isGitHub: true,
  hasGolem: false,
  remoteUrl: 'https://github.example/acme/acme',
  remoteProtocol: 'https',
};

const summary = {
  critical: 1,
  high: 1,
  medium: 1,
  low: 1,
  negligible: 0,
  total: 4,
};

function vulnerability(cve: string, severity: Severity, name = cve): Vulnerability {
  return {
    package: `pkg-${name}`,
    installed: '1.0.0',
    fixedIn: '1.0.1',
    type: 'npm',
    cve,
    severity,
    description: `Description for ${cve}`,
  };
}

function scanResult(overrides: Partial<ScanResult> = {}): ScanResult {
  return {
    repoId: repo.id,
    repoPath: repo.path,
    branch: 'main',
    scannedAt: new Date(Date.now() - 2 * 60_000).toISOString(),
    duration: '12s',
    vulnerabilities: [
      vulnerability('CVE-2026-0001', 'Critical', 'alpha'),
      vulnerability('CVE-2026-0002', 'High', 'beta'),
      vulnerability('CVE-2026-0003', 'Medium', 'gamma'),
      vulnerability('CVE-2026-0004', 'Low', 'delta'),
    ],
    summary,
    rawOutput: '',
    status: 'complete',
    ...overrides,
  };
}

function setDefaultApiMocks() {
  vi.mocked(api.getSecurityResults).mockResolvedValue(null);
  vi.mocked(api.getSecurityStatus).mockResolvedValue({ status: 'idle', repoId: repo.id });
  vi.mocked(api.getSecurityFixState).mockResolvedValue(null);
  vi.mocked(api.triggerSecurityScan).mockResolvedValue({ status: 'started' });
  vi.mocked(api.triggerSecurityFix).mockResolvedValue({ status: 'started' });
  vi.mocked(api.clearSecurityFixState).mockResolvedValue({ status: 'cleared' });
  vi.mocked(api.cancelSecurityFix).mockResolvedValue({ status: 'cancelled' });
  vi.mocked(api.streamSecurityFixStatus).mockImplementation(() => () => {});
}

async function renderSecurityTab() {
  const view = render(<SecurityTab repo={repo} />);
  await waitFor(() => expect(api.getSecurityFixState).toHaveBeenCalled());
  return view;
}

async function flushEffects() {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
  });
}

function latestStreamHandlers(): FixStatusHandlers {
  const calls = vi.mocked(api.streamSecurityFixStatus).mock.calls;
  return calls[calls.length - 1][1];
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.clearAllTimers();
  vi.useRealTimers();
});

beforeEach(() => {
  vi.clearAllMocks();
  setDefaultApiMocks();
  vi.mocked(useLiveRefresh).mockImplementation(() => undefined);
});

describe('SecurityTab pure fix helpers', () => {
  const steps: FixProgress[] = [
    { step: 0, status: 'complete', message: '' },
    { step: 1, status: 'running', message: '' },
    { step: 2, status: 'pending', message: '' },
  ];

  it('finalizes individual and grouped fix steps', () => {
    expect(finalizeFixStep(steps[1], 1, 3, 'done')).toMatchObject({ status: 'complete' });
    expect(finalizeFixStep(steps[1], 1, 3, 'failed')).toMatchObject({ status: 'failed' });
    expect(finalizeFixStep(steps[2], 2, 3, 'failed')).toMatchObject({ status: 'failed' });
    expect(finalizeFixStep(steps[2], 2, 3, 'done')).toMatchObject({ status: 'pending' });

    expect(finalizeSteps(steps, 'failed')).toEqual({
      failedStepNumber: 2,
      steps: [
        { step: 0, status: 'complete', message: '' },
        { step: 1, status: 'failed', message: '' },
        { step: 2, status: 'failed', message: '' },
      ],
    });
  });

  it('marks failed resume steps', () => {
    expect(markStepsForFailedResume(steps[0], 0, 2)).toMatchObject({ status: 'complete' });
    expect(markStepsForFailedResume(steps[1], 1, 2)).toMatchObject({ status: 'failed' });
    expect(markStepsForFailedResume(steps[2], 2, 2)).toBe(steps[2]);
    expect(applyFailedResume(steps, 2).map((step) => step.status)).toEqual(['complete', 'failed', 'pending']);
  });
});

describe('SecurityTab rebuild SBOMs toggle', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it('does not render the toggle when repo.hasGolem is false', async () => {
    await renderSecurityTab();
    expect(screen.queryByText(REBUILD_SBOMS_LABEL)).not.toBeInTheDocument();
  });

  it.each([
    { stored: null, expectedChecked: true, name: 'no stored preference' },
    { stored: 'true', expectedChecked: true, name: 'stored true' },
    { stored: 'false', expectedChecked: false, name: 'stored false' },
  ])('renders checked=$expectedChecked with $name', async ({ stored, expectedChecked }) => {
    if (stored !== null) localStorage.setItem(REBUILD_SBOMS_STORAGE_KEY, stored);
    const golemRepo = { ...repo, hasGolem: true };
    render(<SecurityTab repo={golemRepo} />);
    await waitFor(() => expect(api.getSecurityFixState).toHaveBeenCalled());

    const checkbox = screen.getByRole('checkbox', { name: REBUILD_SBOMS_LABEL });
    expect((checkbox as HTMLInputElement).checked).toBe(expectedChecked);
  });

  it('sends rebuild: true by default and rebuild: false after toggling off', async () => {
    const golemRepo = { ...repo, hasGolem: true };
    vi.mocked(api.getSecurityStatus).mockResolvedValue({ status: 'idle', repoId: golemRepo.id });
    render(<SecurityTab repo={golemRepo} />);
    await waitFor(() => expect(api.getSecurityFixState).toHaveBeenCalled());

    fireEvent.click(screen.getByRole('checkbox', { name: REBUILD_SBOMS_LABEL }));
    fireEvent.click(screen.getByRole('button', { name: 'Run Security Scan' }));
    await waitFor(() => expect(api.triggerSecurityScan).toHaveBeenCalledWith(golemRepo.id, { rebuild: false }));
  });

  it('round-trips the toggle value through localStorage across a remount', async () => {
    const golemRepo = { ...repo, hasGolem: true };
    const { unmount } = render(<SecurityTab repo={golemRepo} />);
    await waitFor(() => expect(api.getSecurityFixState).toHaveBeenCalled());

    fireEvent.click(screen.getByRole('checkbox', { name: REBUILD_SBOMS_LABEL }));
    expect(localStorage.getItem(REBUILD_SBOMS_STORAGE_KEY)).toBe('false');
    unmount();

    vi.clearAllMocks();
    setDefaultApiMocks();
    render(<SecurityTab repo={golemRepo} />);
    await waitFor(() => expect(api.getSecurityFixState).toHaveBeenCalled());
    expect((screen.getByRole('checkbox', { name: REBUILD_SBOMS_LABEL }) as HTMLInputElement).checked).toBe(false);
  });

  it('does not break rendering when localStorage throws', async () => {
    const original = globalThis.localStorage;
    Object.defineProperty(globalThis, 'localStorage', {
      configurable: true,
      value: {
        getItem: () => { throw new Error('storage unavailable'); },
        setItem: () => { throw new Error('storage unavailable'); },
        removeItem: () => { throw new Error('storage unavailable'); },
        clear: () => { throw new Error('storage unavailable'); },
      },
    });

    try {
      const golemRepo = { ...repo, hasGolem: true };
      render(<SecurityTab repo={golemRepo} />);
      await waitFor(() => expect(api.getSecurityFixState).toHaveBeenCalled());

      const checkbox = screen.getByRole('checkbox', { name: REBUILD_SBOMS_LABEL });
      expect((checkbox as HTMLInputElement).checked).toBe(true);

      fireEvent.click(checkbox);
      expect((checkbox as HTMLInputElement).checked).toBe(false);
    } finally {
      Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: original });
    }
  });
});

describe('SecurityTab rendering and workflows', () => {
  it('renders the no-results state and starts or fails scans', async () => {
    vi.mocked(api.getSecurityStatus)
      .mockResolvedValueOnce({ status: 'idle', repoId: repo.id })
      .mockResolvedValue({ status: 'building', repoId: repo.id });
    await renderSecurityTab();

    expect(screen.getByText('No Security Scan Available')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Run Security Scan' }));

    await waitFor(() => expect(api.triggerSecurityScan).toHaveBeenCalledWith(repo.id, { rebuild: true }));
    expect(screen.getByText('Building artifacts...')).toBeInTheDocument();

    fireEvent.click(screen.getByTitle('Cancel scan'));
    expect(screen.getByText('No Security Scan Available')).toBeInTheDocument();

    vi.mocked(api.triggerSecurityScan).mockRejectedValueOnce(new Error('boom'));
    fireEvent.click(screen.getByRole('button', { name: 'Run Security Scan' }));

    await waitFor(() => expect(api.triggerSecurityScan).toHaveBeenCalledTimes(2));
    expect(screen.getByText('No Security Scan Available')).toBeInTheDocument();
  }, 10_000);

  it('polls running scan status and refreshes completed results', async () => {
    vi.mocked(api.getSecurityStatus)
      .mockResolvedValueOnce({ status: 'building', repoId: repo.id })
      .mockResolvedValueOnce({ status: 'complete', repoId: repo.id });
    vi.mocked(api.getSecurityResults)
      .mockResolvedValueOnce(null)
      .mockResolvedValueOnce(scanResult({ scannedAt: new Date(Date.now() - 2 * 60 * 60_000).toISOString() }));

    render(<SecurityTab repo={repo} />);
    await waitFor(() => expect(screen.getByText('Building artifacts...')).toBeInTheDocument());

    await waitFor(() => expect(screen.getByText('Total: 4')).toBeInTheDocument(), { timeout: 3500 });
    expect(screen.getByText(/Scanned 2h ago on branch main/)).toBeInTheDocument();
  });

  it('renders empty successful results, warning banners, filters, and sorting controls', async () => {
    vi.mocked(api.getSecurityResults).mockResolvedValue(scanResult({
      scannedAt: new Date(Date.now() - 26 * 60 * 60_000).toISOString(),
      vulnerabilities: [],
      summary: { critical: 0, high: 0, medium: 0, low: 0, negligible: 0, total: 0 },
      error: 'dependency metadata missing',
    }));

    await renderSecurityTab();

    expect(screen.getByText('Total: 0')).toBeInTheDocument();
    expect(screen.getByText('Scan completed with warnings: dependency metadata missing')).toBeInTheDocument();
    expect(screen.getByText('No vulnerabilities found')).toBeInTheDocument();
    expect(screen.getByText(/Scanned 1d ago on branch main/)).toBeInTheDocument();

    fireEvent.click(screen.getByText('High'));
    expect(screen.getByText('No vulnerabilities found with High severity')).toBeInTheDocument();
    fireEvent.click(screen.getByText('High'));
    expect(screen.getByText('No vulnerabilities found')).toBeInTheDocument();
    fireEvent.click(screen.getByText('Package'));
    fireEvent.click(screen.getByText('Package'));
  });

  it('renders failed scan details and expands raw output', async () => {
    vi.mocked(api.getSecurityResults).mockResolvedValue(scanResult({
      status: 'failed',
      vulnerabilities: [],
      rawOutput: 'build line\nerror: dependency graph failed\nmore details',
      error: undefined,
      scannedAt: new Date(Date.now() - 30_000).toISOString(),
    }));
    vi.mocked(api.getSecurityStatus).mockResolvedValue({ status: 'failed', repoId: repo.id });

    await renderSecurityTab();

    expect(screen.getByText('Security Scan Failed')).toBeInTheDocument();
    expect(screen.getByText(/Last attempt just now/)).toBeInTheDocument();
    expect(screen.getByText('error: dependency graph failed')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Full output' }));
    expect(screen.getByText(/build line/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Full output' }));
    expect(screen.queryByText(/build line/)).not.toBeInTheDocument();
  });

  it('renders fallback errors when cached results are malformed and endpoint calls fail', async () => {
    vi.mocked(api.getSecurityResults).mockResolvedValue({
      ...scanResult({
        rawOutput: `${'x'.repeat(520)}tail`,
        error: undefined,
        scannedAt: new Date(Date.now() - 30 * 60_000).toISOString(),
      }),
      summary: undefined,
    } as unknown as ScanResult);
    vi.mocked(api.getSecurityStatus).mockRejectedValue(new Error('missing'));
    vi.mocked(api.getSecurityFixState).mockRejectedValue(new Error('missing'));

    await renderSecurityTab();

    expect(screen.getByText('Scan Failed')).toBeInTheDocument();
    expect(screen.getByText('The last security scan did not produce usable results.')).toBeInTheDocument();
    expect(screen.getByText(/tail/)).toBeInTheDocument();
  });

  it('uses live refresh callbacks to reload matching repository events', async () => {
    let refreshCallback: ((notification: NotificationData) => void) | undefined;
    let refreshFilter: ((notification: NotificationData) => boolean) | undefined;
    vi.mocked(useLiveRefresh).mockImplementation((_events, cb, options) => {
      refreshCallback = cb;
      refreshFilter = options?.filter;
    });
    vi.mocked(api.getSecurityResults)
      .mockResolvedValueOnce(scanResult({ vulnerabilities: [], summary: { ...summary, total: 0 } }))
      .mockResolvedValueOnce(scanResult({ scannedAt: new Date(Date.now() - 3 * 24 * 60 * 60_000).toISOString() }));

    const notification = (repoId?: string): NotificationData => ({
      id: 'n1',
      type: 'security.scan.complete',
      severity: 'info',
      title: 'Scan complete',
      timestamp: new Date().toISOString(),
      read: false,
      ...(repoId === undefined ? {} : { repoId }),
    });

    await renderSecurityTab();
    expect(refreshFilter?.(notification(repo.id))).toBe(true);
    expect(refreshFilter?.(notification('other'))).toBe(false);
    expect(refreshFilter?.(notification())).toBe(true);

    act(() => refreshCallback?.(notification(repo.id)));

    await waitFor(() => expect(screen.getByText('Total: 4')).toBeInTheDocument());
    expect(screen.getByText(/Scanned 3d ago on branch main/)).toBeInTheDocument();
  });

  it('runs a fix workflow from selected CVEs through progress and success frames', async () => {
    vi.mocked(api.getSecurityResults).mockResolvedValue(scanResult());
    await renderSecurityTab();

    fireEvent.click(screen.getByLabelText('Select CVE-2026-0001'));
    fireEvent.click(screen.getByLabelText('Select CVE-2026-0002'));
    fireEvent.click(screen.getByRole('button', { name: 'Fix 2 CVEs' }));

    await waitFor(() => expect(api.triggerSecurityFix).toHaveBeenCalledWith(repo.id, ['CVE-2026-0001', 'CVE-2026-0002']));
    const handlers = latestStreamHandlers();

    act(() => {
      handlers.onStep?.({ step: 2, status: 'analyzing', message: 'analyzing' });
      handlers.onOutput?.('analyzing CVEs');
      handlers.onHeartbeat?.();
      handlers.onDone?.({ status: 'done', prURL: 'https://github.example/acme/acme/pull/9' });
    });

    expect(screen.getByText('✅ Fix Complete')).toBeInTheDocument();
    expect(screen.getByText('analyzing CVEs')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'View PR' })).toHaveAttribute('href', 'https://github.example/acme/acme/pull/9');
  });

  it('handles fix failure, resume failure, restart success, and cancellation', async () => {
    vi.mocked(api.getSecurityResults).mockResolvedValue(scanResult());
    await renderSecurityTab();

    fireEvent.click(screen.getByLabelText('Select CVE-2026-0001'));
    fireEvent.click(screen.getByRole('button', { name: 'Fix 1 CVE' }));
    await waitFor(() => expect(api.streamSecurityFixStatus).toHaveBeenCalledTimes(1));

    act(() => {
      latestStreamHandlers().onStep?.({ step: 3, status: 'fixing', message: 'fixing' });
      latestStreamHandlers().onDone?.({ status: 'failed', error: 'patch did not apply' });
    });

    expect(screen.getByText('❌ Fix Failed')).toBeInTheDocument();
    expect(screen.getByText('Error: patch did not apply')).toBeInTheDocument();

    vi.mocked(api.triggerSecurityFix).mockRejectedValueOnce(new Error('resume failed'));
    fireEvent.click(screen.getByRole('button', { name: 'Resume from step 3' }));
    await waitFor(() => expect(screen.getByText('Failed to resume fix workflow')).toBeInTheDocument());

    vi.mocked(api.triggerSecurityFix).mockResolvedValueOnce({ status: 'started' });
    fireEvent.click(screen.getByRole('button', { name: 'Restart from scratch' }));
    await waitFor(() => expect(api.triggerSecurityFix).toHaveBeenLastCalledWith(repo.id, ['CVE-2026-0001'], { restart: true }));

    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(api.cancelSecurityFix).toHaveBeenCalledWith(repo.id));
    expect(screen.queryByText('🔧 Fix in Progress')).not.toBeInTheDocument();
  }, 10_000);

  it('shows stalled SSE recovery, retries the connection, and clears stale state', async () => {
    vi.useFakeTimers();
    vi.mocked(api.getSecurityResults).mockResolvedValue(scanResult());
    vi.mocked(api.getSecurityFixState).mockResolvedValue({
      status: 'fixing',
      repoId: repo.id,
      step: 4,
      output: ['existing output'],
      worktreePath: '/repo/security-fix',
    });
    const abort = vi.fn();
    vi.mocked(api.streamSecurityFixStatus).mockReturnValue(abort);

    render(<SecurityTab repo={repo} />);
    await flushEffects();
    expect(api.streamSecurityFixStatus).toHaveBeenCalledTimes(1);

    act(() => {
      vi.advanceTimersByTime(5 * 60_000);
    });

    expect(screen.getByText('Fix appears stalled — the service may have restarted.')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));

    expect(abort).toHaveBeenCalledTimes(1);
    expect(api.streamSecurityFixStatus).toHaveBeenCalledTimes(2);

    act(() => {
      vi.advanceTimersByTime(5 * 60_000);
    });
    vi.mocked(api.clearSecurityFixState).mockRejectedValueOnce(new Error('clear failed'));
    fireEvent.click(screen.getByRole('button', { name: 'Clear & Reset' }));
    await flushEffects();

    expect(api.clearSecurityFixState).toHaveBeenCalledWith(repo.id);
    expect(screen.queryByText('🔧 Fix in Progress')).not.toBeInTheDocument();
  });

  it('says that the last fix is being cleared, and offers nothing to do with it', async () => {
    vi.mocked(api.getSecurityResults).mockResolvedValue(scanResult());
    vi.mocked(api.getSecurityFixState).mockResolvedValue({ status: 'clearing' });
    await renderSecurityTab();

    expect(await screen.findByRole('status')).toHaveTextContent('Clearing the last fix.');
    expect(screen.queryByRole('button', { name: 'Cancel' })).not.toBeInTheDocument();
    expect(screen.queryByText('🔧 Fix in Progress')).not.toBeInTheDocument();
    fireEvent.click(screen.getAllByRole('checkbox')[1]);
    expect(screen.getByRole('button', { name: /Fix 1 CVE/ })).toBeDisabled();
  });

  it('leaves nothing to click on a stalled fix while the request to clear it is held', async () => {
    vi.useFakeTimers();
    vi.mocked(api.getSecurityResults).mockResolvedValue(scanResult());
    vi.mocked(api.getSecurityFixState).mockResolvedValue({ status: 'fixing', step: 3 });
    vi.mocked(api.clearSecurityFixState).mockReturnValue(new Promise(() => {}));

    render(<SecurityTab repo={repo} />);
    await flushEffects();
    act(() => {
      vi.advanceTimersByTime(5 * 60_000);
    });
    fireEvent.click(screen.getByRole('button', { name: 'Clear & Reset' }));

    expect(screen.getByRole('status')).toHaveTextContent('Clearing the last fix.');
    for (const name of ['Cancel', 'Retry', 'Clear & Reset']) {
      expect(screen.queryByRole('button', { name })).not.toBeInTheDocument();
    }
  });

  it('restores failed fix state and resumes after an SSE disconnect', async () => {
    vi.useFakeTimers();
    vi.mocked(api.getSecurityResults).mockResolvedValue(scanResult());
    vi.mocked(api.getSecurityFixState).mockResolvedValue({
      status: 'failed',
      repoId: repo.id,
      step: 2,
      output: ['previous output'],
      error: 'verification failed',
      worktreePath: '/repo/manual',
      prUrl: 'https://github.example/acme/acme/pull/10',
    });
    render(<SecurityTab repo={repo} />);
    await flushEffects();
    expect(screen.getByText('❌ Fix Failed')).toBeInTheDocument();

    expect(screen.getByText('previous output')).toBeInTheDocument();
    expect(screen.getByText('Error: verification failed')).toBeInTheDocument();
    expect(screen.getByText('/repo/manual')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'View PR' })).toHaveAttribute('href', 'https://github.example/acme/acme/pull/10');

    act(() => {
      vi.advanceTimersByTime(5 * 60_000);
    });
    expect(screen.queryByText('Clear & Reset')).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Resume from step 2' }));
    await flushEffects();
    expect(api.triggerSecurityFix).toHaveBeenCalledWith(repo.id, [], { resume: true });
    act(() => {
      latestStreamHandlers().onError?.();
    });
  });

  it('handles trigger fix and restart failures', async () => {
    vi.mocked(api.getSecurityResults).mockResolvedValue(scanResult());
    vi.mocked(api.triggerSecurityFix).mockRejectedValueOnce(new Error('start failed'));

    await renderSecurityTab();
    fireEvent.click(screen.getByLabelText('Select CVE-2026-0001'));
    fireEvent.click(screen.getByRole('button', { name: 'Fix 1 CVE' }));

    await waitFor(() => expect(screen.getByText('Failed to start fix workflow')).toBeInTheDocument());

    vi.mocked(api.triggerSecurityFix).mockRejectedValueOnce(new Error('restart failed'));
    fireEvent.click(screen.getByRole('button', { name: 'Restart from scratch' }));

    await waitFor(() => expect(screen.getByText('Failed to restart fix workflow')).toBeInTheDocument());
  }, 10_000);
});
