import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { GolemOpsTab } from './GolemOpsTab';
import type { Repository } from './RepoCard';

const mocks = vi.hoisted(() => ({
  getGolemClusters: vi.fn(),
  refreshJobs: vi.fn(),
  streamCommand: vi.fn(),
  followCommand: vi.fn(),
  listJobs: vi.fn(),
  appendEntry: vi.fn(),
  handleClear: vi.fn(),
  handleOutputClick: vi.fn(),
  handleScroll: vi.fn(),
  isLoading: false,
}));

vi.mock('./jobs/jobStore', () => ({ refreshJobs: mocks.refreshJobs }));

vi.mock('../api/client', () => ({
  api: {
    getGolemClusters: mocks.getGolemClusters,
    listJobs: mocks.listJobs,
  },
}));

vi.mock('../lib/command-stream', () => ({
  nowTimestamp: () => '12:00:00',
  streamCommand: mocks.streamCommand,
  followCommand: mocks.followCommand,
  resumedCommandLine: (job: { label: string }) => ({ text: `$ ${job.label}`, stream: 'command' }),
  buildStreamCallbacks: (setOutput: (fn: (prev: Array<{ text: string; stream: string }>) => Array<{ text: string; stream: string }>) => void) => ({
    onOutput: (text: string, stream: string) => {
      setOutput(prev => [...prev, { text, stream }]);
    },
    onDone: (exitCode: number, duration: string) => {
      setOutput(prev => [...prev, { text: `Command exited with code ${exitCode} in ${duration}`, stream: exitCode === 0 ? 'stdout' : 'stderr' }]);
    },
    onError: (message: string) => {
      setOutput(prev => [...prev, { text: `Error: ${message}`, stream: 'stderr' }]);
    },
  }),
}));

vi.mock('../hooks/useSessionOutput', async () => {
  const React = await import('react');

  return {
    useSessionOutput: () => {
      const [output, setOutput] = React.useState<Array<{ text: string; stream: string; timestamp?: string }>>([]);
      const [running, setRunning] = React.useState(false);
      const outputRef = React.useRef(null);

      return {
        output,
        setOutput,
        running,
        setRunning,
        isLoading: mocks.isLoading,
        appendEntry: mocks.appendEntry,
        handleClear: mocks.handleClear,
        handleOutputClick: mocks.handleOutputClick,
        outputRef,
        handleScroll: mocks.handleScroll,
      };
    },
  };
});

vi.mock('./SessionOutputPane', () => ({
  SessionOutputPane: ({ output, running, isLoading, emptyMessage, onClear }: {
    output: Array<{ text: string; stream: string; timestamp?: string }>;
    running: boolean;
    isLoading?: boolean;
    emptyMessage: React.ReactNode;
    onClear: () => void;
  }) => (
    <section aria-label="session output">
      {isLoading && <div role="status">Loading output</div>}
      {running && <div role="status">Running command</div>}
      {output.length === 0 ? (
        <div>{emptyMessage}</div>
      ) : (
        <ul>
          {output.map((line, index) => (
            <li key={`${line.text}-${index}`} data-stream={line.stream}>
              {line.timestamp ? `${line.timestamp} ` : ''}
              {line.text}
            </li>
          ))}
        </ul>
      )}
      <button type="button" onClick={onClear}>Clear output</button>
    </section>
  ),
}));

function makeRepo(overrides: Partial<Repository> = {}): Repository {
  return {
    id: 'repo-1',
    name: 'acme-arcanum',
    path: '/workspace/acme-arcanum',
    branch: 'main',
    status: 'clean',
    lastCommit: 'abc123',
    lastPull: '1h ago',
    ahead: 0,
    behind: 0,
    uncommittedChanges: 0,
    isGitHub: true,
    hasGolem: true,
    remoteUrl: 'git@github.com:duplicateguid/repo-warden.git',
    remoteProtocol: 'ssh',
    worktrees: [],
    ...overrides,
  };
}

function renderTab() {
  return render(<GolemOpsTab repo={makeRepo()} />);
}

describe('GolemOpsTab', () => {
  beforeEach(() => {
    mocks.getGolemClusters.mockResolvedValue({ active: '', clusters: [] });
    mocks.streamCommand.mockResolvedValue({ entryId: 'server-entry-1', exitCode: 0, duration: '1s', output: [{ text: 'done', stream: 'stdout' }] });
    mocks.listJobs.mockResolvedValue({ jobs: [] });
    mocks.isLoading = false;
  });

  afterEach(() => {
    vi.clearAllMocks();
  });

  it('renders command groups, empty output, and tolerates missing Golem cluster config', async () => {
    mocks.getGolemClusters.mockRejectedValueOnce(new Error('not configured'));
    mocks.isLoading = true;

    renderTab();

    expect(screen.getByText('Build')).toBeInTheDocument();
    expect(screen.getByText('Deploy')).toBeInTheDocument();
    expect(screen.getByText('Validate')).toBeInTheDocument();

    for (const label of ['Build All', 'Images', 'Charts', 'Projects', 'Deploy All', 'Validate All', 'Security']) {
      expect(screen.getAllByRole('button', { name: label }).length).toBeGreaterThan(0);
    }

    expect(screen.getByLabelText('session output')).toHaveTextContent('Select a command above to run it against acme-arcanum');
    expect(screen.getByRole('status')).toHaveTextContent('Loading output');
    await waitFor(() => expect(mocks.getGolemClusters).toHaveBeenCalledTimes(1));
    expect(screen.queryByRole('combobox')).not.toBeInTheDocument();
  });

  it('populates clusters, selects a deploy target, and streams a running command', async () => {
    const user = userEvent.setup();
    let finishStream!: (value: { entryId: string; exitCode: number; duration: string; output: Array<{ text: string; stream: string }> }) => void;
    mocks.getGolemClusters.mockResolvedValueOnce({
      active: 'prod',
      clusters: [
        { name: 'prod', kubeContext: 'prod', registries: [] },
        { name: 'staging', kubeContext: 'staging', registries: [] },
      ],
    });
    mocks.streamCommand.mockImplementationOnce(async (opts) => {
      opts.onOutput('deploying', 'stdout');
      return new Promise(resolve => {
        finishStream = resolve;
      });
    });

    renderTab();

    const clusterSelect = await screen.findByRole('combobox');
    expect(screen.getByRole('option', { name: 'prod (active)' })).toBeInTheDocument();
    await user.selectOptions(clusterSelect, 'staging');
    await user.click(screen.getByLabelText('Skip Validation'));
    await user.click(screen.getByRole('button', { name: 'Deploy All' }));

    expect(mocks.streamCommand).toHaveBeenCalledWith(expect.objectContaining({
      command: 'gol deploy --skip-validation --cluster staging',
      repo: '/workspace/acme-arcanum',
      tab: 'golem',
      source: 'golem:deploy',
    }));
    expect(screen.getByRole('status')).toHaveTextContent('Running command');
    expect(screen.getByText('12:00:00 $ gol deploy --skip-validation --cluster staging')).toBeInTheDocument();
    expect(screen.getByText('deploying')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Deploy All' })).toBeDisabled();

    finishStream({ entryId: 'server-entry-2', exitCode: 0, duration: '2s', output: [{ text: 'deployed', stream: 'stdout' }] });

    await waitFor(() => expect(screen.queryByRole('status')).not.toBeInTheDocument());
    expect(mocks.appendEntry).toHaveBeenCalledWith(expect.objectContaining({
      id: 'server-entry-2',
      tab: 'golem',
      command: 'gol deploy --skip-validation --cluster staging',
      output: [{ text: 'deployed', stream: 'stdout' }],
      exit_code: 0,
      duration: '2s',
      source: 'golem:deploy',
    }));
  });

  it('picks up a command that still runs and adds it to the history when it ends', async () => {
    const job = { id: 'job-1', kind: 'command', repoId: 'repo-1', label: 'gol build', state: 'running' };
    mocks.listJobs.mockResolvedValue({ jobs: [job] });
    let finish!: (value: unknown) => void;
    mocks.followCommand.mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));

    renderTab();

    expect(await screen.findByText('$ gol build')).toBeInTheDocument();
    expect(mocks.listJobs).toHaveBeenCalledWith('repo-1');
    expect(screen.getByRole('button', { name: 'Build All' })).toBeDisabled();
    expect(mocks.followCommand).toHaveBeenCalledWith(expect.objectContaining({ job }));

    finish({ entryId: 'job-1', exitCode: 0, duration: '9s', output: [] });
    await waitFor(() => expect(screen.getByRole('button', { name: 'Build All' })).toBeEnabled());
    expect(mocks.appendEntry).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ id: 'job-1', tab: 'golem', command: 'gol build' }));
  });

  it('reads the jobs again once a command is started as one', async () => {
    const user = userEvent.setup();
    mocks.streamCommand.mockImplementationOnce(async (opts: { onJob?: () => void }) => {
      opts.onJob?.();
      return { exitCode: 0, duration: '0s', output: [] };
    });

    renderTab();
    await user.click(screen.getByRole('button', { name: 'Build All' }));

    expect(mocks.refreshJobs).toHaveBeenCalledTimes(1);
  });

  it('records no entry for a command the server did not record', async () => {
    const user = userEvent.setup();
    mocks.streamCommand.mockResolvedValueOnce({ exitCode: 0, duration: '0s', output: [] });

    renderTab();
    await user.click(screen.getByRole('button', { name: 'Build All' }));

    await waitFor(() => expect(screen.queryByRole('status')).not.toBeInTheDocument());
    expect(mocks.streamCommand).toHaveBeenCalledTimes(1);
    expect(mocks.appendEntry).not.toHaveBeenCalled();
  });

  it('runs non-deploy commands without cluster flags and records stream failures', async () => {
    const user = userEvent.setup();
    mocks.streamCommand.mockRejectedValueOnce(new Error('boom'));

    renderTab();
    await user.click(screen.getByRole('button', { name: 'Security' }));

    await waitFor(() => expect(screen.getByText('Error: boom')).toBeInTheDocument());
    expect(mocks.streamCommand).toHaveBeenCalledWith(expect.objectContaining({
      command: 'gol validate security',
      source: 'golem:validate:security',
    }));
    expect(mocks.appendEntry).not.toHaveBeenCalled();
  });
});
