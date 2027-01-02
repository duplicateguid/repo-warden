import { act, fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { InstructionFinding, InstructionFindingKind } from '../../api/client';
import { AGENT_AT_WORK_REASON } from './agentAtWork';
import { FindingAction, PARTIAL_REASON, PASS_RUNNING_REASON, ShortenFile, TIGHTEN_LABEL, TightenButton, type PaneActions } from './PassActions';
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
  it('starts a pass on the file and shows why it was refused', async () => {
    const pass = passState({ start: vi.fn().mockRejectedValue(new Error('no pass can be made on this file')) });
    render(<TightenButton fileId="main" pass={pass} />);
    await act(async () => void fireEvent.click(button(TIGHTEN_LABEL)));
    expect(pass.start).toHaveBeenCalledWith('main');
    expect(screen.getByRole('alert')).toHaveTextContent('no pass can be made on this file');
  });

  it('is off while a pass runs, saying why', () => {
    render(<TightenButton fileId="main" pass={passState({ running: true })} />);
    expect(button(TIGHTEN_LABEL)).toBeDisabled();
    expect(button(TIGHTEN_LABEL)).toHaveAttribute('title', PASS_RUNNING_REASON);
  });
});

describe('FindingAction', () => {
  it.each(['missing', 'broken', 'risk'] as const)('offers nothing for %s', (kind) => {
    const { container } = render(<FindingAction finding={finding(kind)} report={TABLE_REPORT} actions={actions()} />);
    expect(container).toBeEmptyDOMElement();
  });

  it('shortens the file of a weight finding, and offers nothing without one', () => {
    const offered = actions();
    const { container, rerender } = render(<FindingAction finding={finding('weight')} report={TABLE_REPORT} actions={offered} />);
    expect(container).toBeEmptyDOMElement();
    rerender(<FindingAction finding={finding('weight', { fileId: 'main' })} report={TABLE_REPORT} actions={offered} />);
    fireEvent.click(button(TIGHTEN_LABEL));
    expect(offered.pass.start).toHaveBeenCalledWith('main');
  });

  describe.each(['wrong_tool', 'drift'] as const)('for %s', (kind) => {
    it.each([
      { label: 'Move into AGENTS.md', fix: 'migrate' },
      { label: 'Remove', fix: 'remove' },
    ] as const)('previews $fix at one press of "$label"', async ({ label, fix }) => {
      const offered = actions();
      render(<FindingAction finding={finding(kind)} report={TABLE_REPORT} actions={offered} />);
      await act(async () => void fireEvent.click(button(label)));
      expect(offered.fix).toHaveBeenCalledWith('f1', fix);
    });
  });

  it('takes one press at a time', () => {
    const fix = vi.fn(() => new Promise<void>(() => undefined));
    render(<FindingAction finding={finding('drift')} report={TABLE_REPORT} actions={actions({ fix })} />);
    fireEvent.click(button('Remove'));
    expect(button('Remove')).toBeDisabled();
    expect(button('Move into AGENTS.md')).toBeDisabled();
  });

  it('shows why a fix was refused', async () => {
    const fix = vi.fn().mockRejectedValue(new Error('there is nothing to remove'));
    render(<FindingAction finding={finding('drift')} report={TABLE_REPORT} actions={actions({ fix })} />);
    await act(async () => void fireEvent.click(button('Remove')));
    expect(screen.getByRole('alert')).toHaveTextContent('there is nothing to remove');
    expect(button('Remove')).toBeEnabled();
  });

  const partial = { ...TABLE_REPORT, repos: TABLE_REPORT.repos.map((repo) => ({ ...repo, partial: repo.repoId === 'kite' })) };
  it.each([
    { where: 'in a partial repository', report: partial, agentRepoIds: [], reason: PARTIAL_REASON },
    { where: 'while an agent works there', report: partial, agentRepoIds: ['kite'], reason: AGENT_AT_WORK_REASON },
  ])('has both fixes off $where, saying why', ({ report, agentRepoIds, reason }) => {
    render(<FindingAction finding={finding('drift')} report={report} actions={actions({ agentRepoIds })} />);
    for (const label of ['Move into AGENTS.md', 'Remove']) {
      expect(button(label)).toBeDisabled();
      expect(button(label)).toHaveAttribute('title', reason);
    }
  });

  it('shortens no file that is linked into a repository where an agent works', () => {
    const files = TABLE_REPORT.files.map((file) => ({ ...file, realRepoId: file.id === 'main' ? 'anvil' : '' }));
    const weight = finding('weight', { fileId: 'main', repoId: '' });
    render(<FindingAction finding={weight} report={{ ...TABLE_REPORT, files }} actions={actions({ agentRepoIds: ['anvil'] })} />);
    expect(button(TIGHTEN_LABEL)).toBeDisabled();
    expect(button(TIGHTEN_LABEL)).toHaveAttribute('title', AGENT_AT_WORK_REASON);
  });
});

describe('ShortenFile', () => {
  const [base] = TABLE_REPORT.files;
  it.each([
    { tokens: 500, kind: null, offered: false },
    { tokens: 501, kind: null, offered: true },
    { tokens: 90, kind: 'weight', offered: true },
    { tokens: 90, kind: 'broken', offered: false },
  ] as const)('is offered: $offered, for $tokens tokens and the finding $kind', ({ tokens, kind, offered }) => {
    const file = { ...base, tokens };
    const findings = kind ? [finding(kind, { fileId: file.id })] : [];
    render(<ShortenFile report={{ ...TABLE_REPORT, findings }} file={file} actions={actions()} />);
    expect(screen.queryByRole('button', { name: TIGHTEN_LABEL }) !== null).toBe(offered);
  });
});
