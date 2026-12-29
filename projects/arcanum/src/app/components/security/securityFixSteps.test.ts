// @vitest-environment node
import { describe, expect, it } from 'vitest';

import { finalizeFixStep, markStepsForFailedResume, finalizeSteps, applyFailedResume } from './securityFixSteps';
import type { FixProgress } from './types';

const step = (status: FixProgress['status'], n = 0): FixProgress => ({ step: n, status, message: '' });

describe('finalizeFixStep', () => {
  it('marks the last step failed when the run did not finish', () => {
    expect(finalizeFixStep(step('running'), 2, 3, 'failed')).toMatchObject({ status: 'failed' });
  });

  it('settles running/complete steps to complete on success', () => {
    expect(finalizeFixStep(step('running'), 0, 3, 'done')).toMatchObject({ status: 'complete' });
    expect(finalizeFixStep(step('complete'), 1, 3, 'done')).toMatchObject({ status: 'complete' });
  });

  it('marks a still-running middle step failed on failure', () => {
    expect(finalizeFixStep(step('running'), 0, 3, 'failed')).toMatchObject({ status: 'failed' });
  });

  it('leaves complete steps untouched on failure', () => {
    expect(finalizeFixStep(step('complete'), 0, 3, 'failed')).toMatchObject({ status: 'complete' });
  });

  it('leaves pending steps untouched', () => {
    expect(finalizeFixStep(step('pending'), 0, 3, 'done')).toMatchObject({ status: 'pending' });
  });
});

describe('markStepsForFailedResume', () => {
  it('completes steps before the failed step', () => {
    expect(markStepsForFailedResume(step('pending'), 0, 3)).toMatchObject({ status: 'complete' });
  });

  it('marks the failed step failed', () => {
    expect(markStepsForFailedResume(step('pending'), 2, 3)).toMatchObject({ status: 'failed' });
  });

  it('leaves steps after the failed step untouched', () => {
    expect(markStepsForFailedResume(step('pending'), 4, 3)).toMatchObject({ status: 'pending' });
  });
});

describe('finalizeSteps', () => {
  const steps: FixProgress[] = [step('complete', 0), step('running', 1), step('pending', 2)];

  it('settles every step to complete on success with no failed step', () => {
    const { steps: out, failedStepNumber } = finalizeSteps(steps, 'done');
    expect(out.map(s => s.status)).toEqual(['complete', 'complete', 'pending']);
    expect(failedStepNumber).toBeUndefined();
  });

  it('reports the 1-based running step number on failure', () => {
    const { steps: out, failedStepNumber } = finalizeSteps(steps, 'failed');
    expect(failedStepNumber).toBe(2);
    expect(out[1].status).toBe('failed');
  });

  it('reports no failed step when nothing was running on failure', () => {
    const done: FixProgress[] = [step('complete', 0), step('complete', 1)];
    expect(finalizeSteps(done, 'failed').failedStepNumber).toBeUndefined();
  });
});

describe('applyFailedResume', () => {
  it('completes earlier steps and fails the failed step', () => {
    const out = applyFailedResume([step('pending', 0), step('pending', 1), step('pending', 2)], 2);
    expect(out.map(s => s.status)).toEqual(['complete', 'failed', 'pending']);
  });
});
