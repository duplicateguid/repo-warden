// @vitest-environment node
import { describe, expect, it } from 'vitest';

import {
  buildFixStepsFromBackend,
  deriveRestoredFixState,
  isRunningFixStatus,
} from './securityFixSteps';
import { shouldPollScanStatus } from './securityScan';

describe('SecurityTab status helpers', () => {
  it.each([
    ['building', true],
    ['scanning', true],
    ['complete', false],
    ['failed', false],
    ['idle', false],
  ] as const)('shouldPollScanStatus(%s) is %s', (status, expected) => {
    expect(shouldPollScanStatus(status)).toBe(expected);
  });

  it.each([
    ['creating_worktree', true],
    ['analyzing', true],
    ['fixing', true],
    ['committing', true],
    ['verifying', true],
    ['creating_pr', true],
    ['done', false],
    ['failed', false],
    ['idle', false],
  ])('isRunningFixStatus(%s) is %s', (status, expected) => {
    expect(isRunningFixStatus(status)).toBe(expected);
  });
});

describe('buildFixStepsFromBackend', () => {
  it.each([
    { backendStep: 1, statuses: ['running', 'pending', 'pending', 'pending', 'pending', 'pending'] },
    { backendStep: 3, statuses: ['complete', 'complete', 'running', 'pending', 'pending', 'pending'] },
    { backendStep: 6, statuses: ['complete', 'complete', 'complete', 'complete', 'complete', 'running'] },
  ])('builds step states for backend step $backendStep', ({ backendStep, statuses }) => {
    expect(buildFixStepsFromBackend(backendStep).map((step) => step.status)).toEqual(statuses);
  });
});

describe('deriveRestoredFixState', () => {
  it.each([
    { name: 'missing state', input: null, expected: null },
    { name: 'idle state', input: { status: 'idle' }, expected: null },
    {
      name: 'running state',
      input: { status: 'fixing', output: ['a'], prUrl: 'https://example.com/pr/1', step: 2, worktreePath: '/repo' },
      expected: {
        status: 'fixing',
        output: ['a'],
        prUrl: 'https://example.com/pr/1',
        step: 2,
        worktreePath: '/repo',
        failedStep: undefined,
        shouldResume: true,
      },
    },
    {
      name: 'failed state',
      input: { status: 'failed', error: 'boom', step: 4 },
      expected: {
        status: 'failed',
        error: 'boom',
        step: 4,
        failedStep: 4,
        shouldResume: false,
      },
    },
  ])('derives $name', ({ input, expected }) => {
    expect(deriveRestoredFixState(input)).toEqual(expected);
  });
});
