import { fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { FixWorkflowPanel } from './FixWorkflowPanel';
import type { FixProgress, FixStatus } from './types';

const allStepStates: FixProgress[] = [
  { step: 0, status: 'complete', message: 'done' },
  { step: 1, status: 'running', message: 'running' },
  { step: 2, status: 'failed', message: 'failed' },
  { step: 3, status: 'pending', message: 'pending' },
  { step: 4, status: 'pending', message: 'pending' },
  { step: 5, status: 'pending', message: 'pending' },
];

function renderPanel(overrides: Partial<React.ComponentProps<typeof FixWorkflowPanel>> = {}) {
  const props = {
    status: 'fixing' as FixStatus,
    steps: allStepStates,
    output: ['line one', 'line two'],
    prURL: null,
    onCancel: vi.fn(),
    ...overrides,
  };

  const view = render(<FixWorkflowPanel {...props} />);
  return { ...view, props };
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.clearAllTimers();
  vi.useRealTimers();
});

describe('FixWorkflowPanel rendering', () => {
  it('renders running steps, output, cancel action, and collapses content', () => {
    const { props } = renderPanel();

    expect(screen.getByText('🔧 Fix in Progress')).toBeInTheDocument();
    for (const label of ['Create worktree', 'Analyze CVEs', 'Apply fixes', 'Commit & push', 'Verify fixes', 'Create PR']) {
      expect(screen.getByText(label)).toBeInTheDocument();
    }
    expect(screen.getByText('line one')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(props.onCancel).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('button', { name: /Fix in Progress/i }));
    expect(screen.queryByText('line one')).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: /Fix in Progress/i }));
    expect(screen.getByText('line one')).toBeInTheDocument();
  });

  it('renders stalled recovery actions when callbacks are provided', () => {
    const onRetryConnection = vi.fn();
    const onClearStaleState = vi.fn();
    renderPanel({ stalled: true, onRetryConnection, onClearStaleState });

    expect(screen.getByText('Fix appears stalled — the service may have restarted.')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    fireEvent.click(screen.getByRole('button', { name: 'Clear & Reset' }));

    expect(onRetryConnection).toHaveBeenCalledTimes(1);
    expect(onClearStaleState).toHaveBeenCalledTimes(1);
  });

  it('omits optional stalled actions when callbacks are absent', () => {
    renderPanel({ stalled: true });

    expect(screen.getByText('Fix appears stalled — the service may have restarted.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Clear & Reset' })).not.toBeInTheDocument();
  });

  it('renders failed recovery details and invokes resume and restart', () => {
    const onResume = vi.fn();
    const onRestart = vi.fn();
    renderPanel({
      status: 'failed',
      failedStep: 3,
      worktreePath: '/repo/worktrees/security-fix',
      onResume,
      onRestart,
    });

    expect(screen.getByText('❌ Fix Failed')).toBeInTheDocument();
    expect(screen.getByText('Worktree preserved for manual inspection:')).toBeInTheDocument();
    expect(screen.getByText('/repo/worktrees/security-fix')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Resume from step 3' }));
    fireEvent.click(screen.getByRole('button', { name: 'Restart from scratch' }));

    expect(onResume).toHaveBeenCalledTimes(1);
    expect(onRestart).toHaveBeenCalledTimes(1);
  });

  it('renders completed state with a pull request link and no output panel', () => {
    renderPanel({
      status: 'done',
      output: [],
      steps: [{ step: 5, status: 'complete', message: 'done' }],
      prURL: 'https://github.example/pull/123',
    });

    expect(screen.getByText('✅ Fix Complete')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Cancel' })).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'View PR' })).toHaveAttribute('href', 'https://github.example/pull/123');
  });

  it('falls back to pending styling for an unknown step status', () => {
    renderPanel({
      steps: [{ step: 0, status: 'unknown' as FixProgress['status'], message: 'unexpected' }],
      output: [],
    });

    expect(screen.getByText('Create worktree').parentElement).toHaveClass('text-[var(--arc-text-muted)]');
  });
});
