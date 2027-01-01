import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { elapsed, PassRun } from './PassRun';
import { passFixture, passState } from './passFixtures';
import { TABLE_REPORT } from './tableFixture';

const show = (fields: Parameters<typeof passState>[0]) => {
  const passes = passState(fields);
  render(<PassRun report={TABLE_REPORT} passes={passes} />);
  return passes;
};

describe('elapsed', () => {
  it.each([
    { ms: 0, want: '0:00' },
    { ms: 42_900, want: '0:42' },
    { ms: 605_000, want: '10:05' },
    { ms: -5_000, want: '0:00' },
  ])('is $want after $ms ms', ({ ms, want }) => {
    expect(elapsed(new Date(0).toISOString(), ms)).toBe(want);
  });
});

describe('PassRun', () => {
  it('shows nothing without a pass', () => {
    show({});
    expect(screen.queryByRole('region', { name: 'Agent' })).toBeNull();
  });

  // deferred: instructions-ux
  it.skip('shows the running pass, its output with hidden characters written out, and cancels', () => {
    const passes = show({ pass: passFixture({ output: ['a\u202Eb'] }), running: true });
    expect(screen.getByRole('status')).toHaveTextContent('Tightening CLAUDE.md with Claude');
    expect(screen.getByLabelText('Agent output')).toHaveTextContent('aU+202Eb');
    expect(screen.getByRole('region', { name: 'Agent' })).toHaveTextContent('The agent cannot write or reach the network.');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(passes.cancel).toHaveBeenCalled();
  });

  // deferred: instructions-ux
  it.skip.each([
    { status: 'failed', title: 'Could not tighten CLAUDE.md' },
    { status: 'stopped', title: 'Stopped tightening CLAUDE.md' },
    { status: 'succeeded', title: 'Tightened CLAUDE.md' },
  ] as const)('says how a $status pass ended, and is dismissed', ({ status, title }) => {
    const passes = show({ pass: passFixture({ status, error: 'why', output: [] }), error: 'also' });
    expect(screen.getByRole('status')).toHaveTextContent(title);
    expect(screen.getAllByRole('alert').map((each) => each.textContent)).toEqual(['why', 'also']);
    expect(screen.queryByLabelText('Agent output')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }));
    expect(passes.dismiss).toHaveBeenCalled();
  });

  // deferred: instructions-ux
  it.skip('does without the name of a file that is gone', () => {
    show({ pass: passFixture({ fileId: 'nothing' }), running: true });
    expect(screen.getByRole('status')).toHaveTextContent('Tightening a file');
  });
});
