import { act, fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { InstructionFinding, InstructionFindingKind } from '../../api/client';
import { FindingAction, PARTIAL_REASON, TightenButton, type PaneActions } from './PassActions';
import { agentControl, passState } from './passFixtures';
import { TABLE_REPORT } from './tableFixture';

const finding = (kind: InstructionFindingKind, fields: Partial<InstructionFinding> = {}): InstructionFinding => ({
  id: 'f1',
  kind,
  fileId: '',
  repoId: 'kite',
  text: 't',
  tool: '',
  ...fields,
});

const actions = (fields: Partial<PaneActions> = {}): PaneActions => ({
  pass: passState(),
  fix: vi.fn().mockResolvedValue(undefined),
  agent: agentControl(),
  agentRepoIds: [],
  endedSessions: new Map(),
  ...fields,
});

const button = (name: string) => screen.getByRole('button', { name });

describe('TightenButton', () => {
  // deferred: instructions-ux
  it.skip('starts a pass on the file and shows why it was refused', async () => {
    const pass = passState({ start: vi.fn().mockRejectedValue(new Error('no pass can be made on this file')) });
    render(<TightenButton fileId="main" pass={pass} />);
    await act(async () => void fireEvent.click(button('Tighten with agent')));
    expect(pass.start).toHaveBeenCalledWith('main');
    expect(screen.getByRole('alert')).toHaveTextContent('no pass can be made on this file');
  });

  // deferred: instructions-ux
  it.skip('is off while a pass runs, saying why', () => {
    render(<TightenButton fileId="main" pass={passState({ running: true })} />);
    expect(button('Tighten with agent')).toBeDisabled();
    expect(button('Tighten with agent')).toHaveAttribute('title', 'Another pass is running.');
  });
});

describe('FindingAction', () => {
  it.each(['missing', 'broken', 'risk'] as const)('offers nothing for %s', (kind) => {
    const { container } = render(<FindingAction finding={finding(kind)} report={TABLE_REPORT} actions={actions()} />);
    expect(container).toBeEmptyDOMElement();
  });

  // deferred: instructions-ux
  it.skip('proposes a pass for a weight finding of a file, and nothing without one', () => {
    const offered = actions();
    const { container, rerender } = render(<FindingAction finding={finding('weight')} report={TABLE_REPORT} actions={offered} />);
    expect(container).toBeEmptyDOMElement();
    rerender(<FindingAction finding={finding('weight', { fileId: 'main' })} report={TABLE_REPORT} actions={offered} />);
    fireEvent.click(button('Propose…'));
    expect(offered.pass.start).toHaveBeenCalledWith('main');
  });

  // deferred: instructions-ux
  it.skip.each([
    { kind: 'wrong_tool', choice: 'Remove', fix: 'remove' },
    { kind: 'drift', choice: 'Migrate', fix: 'migrate' },
  ] as const)('makes the $fix fix of a $kind finding', async ({ kind, choice, fix }) => {
    const offered = actions();
    render(<FindingAction finding={finding(kind)} report={TABLE_REPORT} actions={offered} />);
    expect(screen.queryByRole('button', { name: choice })).toBeNull();
    fireEvent.click(button('Fix…'));
    await act(async () => void fireEvent.click(button(choice)));
    expect(offered.fix).toHaveBeenCalledWith('f1', fix);
  });

  // deferred: instructions-ux
  it.skip('shows why a fix was refused', async () => {
    const fix = vi.fn().mockRejectedValue(new Error('there is nothing to remove'));
    render(<FindingAction finding={finding('drift')} report={TABLE_REPORT} actions={actions({ fix })} />);
    fireEvent.click(button('Fix…'));
    await act(async () => void fireEvent.click(button('Remove')));
    expect(screen.getByRole('alert')).toHaveTextContent('there is nothing to remove');
  });

  // deferred: instructions-ux
  it.skip('offers no fix in a partial repository, saying why', () => {
    const repos = TABLE_REPORT.repos.map((repo) => ({ ...repo, partial: repo.repoId === 'kite' }));
    render(<FindingAction finding={finding('drift')} report={{ ...TABLE_REPORT, repos }} actions={actions()} />);
    expect(button('Fix…')).toBeDisabled();
    expect(button('Fix…')).toHaveAttribute('title', PARTIAL_REASON);
  });
});
