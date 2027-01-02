import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { InstructionFinding, InstructionFindingKind } from '../../api/client';
import { accentAction, neutralAction } from '../../lib/controls';
import { SHORTENING_REASON } from './agentAtWork';
import { AGENT_OPEN_REASON, AgentSection, EDIT_LABEL } from './AgentSection';
import { AGENT_SESSION_LABELS } from './agentSession';
import { agentControl, agentSessionFixture } from './passFixtures';
import { TABLE_REPORT } from './tableFixture';

const REPO = TABLE_REPORT.repos.find((repo) => repo.repoId === 'kite')!;
const finding = (kind: InstructionFindingKind): InstructionFinding => ({ id: kind, kind, fileId: '', repoId: 'kite', text: kind, tool: '' });

const show = (kinds: InstructionFindingKind[], agent = agentControl(), fileIds = REPO.fileIds, blocked = '') => {
  render(<AgentSection report={TABLE_REPORT} repo={{ ...REPO, fileIds }} findings={kinds.map(finding)} agent={agent} blocked={blocked} />);
  return agent;
};
const names = () => screen.queryAllByRole('button').map((button) => button.textContent);

describe('AgentSection', () => {
  it.each([
    { kinds: ['missing'], files: [], offered: [AGENT_SESSION_LABELS.draft] },
    { kinds: ['missing', 'drift'], files: [], offered: [AGENT_SESSION_LABELS.draft] },
    { kinds: ['drift', 'weight'], files: ['a'], offered: [AGENT_SESSION_LABELS.shared_source] },
    { kinds: ['weight'], files: ['a'], offered: [AGENT_SESSION_LABELS.work] },
    { kinds: ['wrong_tool'], files: [], offered: [AGENT_SESSION_LABELS.work] },
    { kinds: [], files: ['a'], offered: [EDIT_LABEL] },
    { kinds: [], files: [], offered: [] },
  ] as const)('offers $offered for findings $kinds and files $files', ({ kinds, files, offered }) => {
    show([...kinds], agentControl(), [...files]);
    expect(names()).toEqual(offered);
  });

  it.each([
    { kinds: ['missing'], kind: 'draft' },
    { kinds: ['drift'], kind: 'shared_source' },
    { kinds: ['weight'], kind: 'work' },
    { kinds: [], kind: 'work' },
  ] as const)('starts $kind for findings $kinds, with the repository and the active tool', ({ kinds, kind }) => {
    const agent = show([...kinds]);
    fireEvent.click(screen.getByRole('button'));
    expect(agent.start).toHaveBeenCalledWith('kite', kind, TABLE_REPORT.activeTool);
  });

  it('stands back where there is no finding to work on', () => {
    show([]);
    expect(screen.getByRole('button', { name: EDIT_LABEL })).toHaveClass(...neutralAction('sm').split(' '));
    show(['drift']);
    expect(screen.getByRole('button', { name: AGENT_SESSION_LABELS.shared_source })).toHaveClass(...accentAction('purple', 'sm').split(' '));
  });

  it('is off while something else works there, saying what', () => {
    show([], agentControl(), REPO.fileIds, SHORTENING_REASON);
    expect(screen.getByRole('button', { name: EDIT_LABEL })).toBeDisabled();
    expect(screen.getByText(SHORTENING_REASON)).toBeInTheDocument();
  });

  it('says that the agent is open below, and ends it', () => {
    const agent = show([], agentControl(agentSessionFixture()));
    expect(screen.getByText(/Claude is open in the terminal below/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'End session' }));
    expect(agent.end).toHaveBeenCalled();
  });

  it('offers no second terminal while one is open elsewhere', () => {
    show([], agentControl(agentSessionFixture({ repoId: 'busy' })));
    const button = screen.getByRole('button', { name: EDIT_LABEL });
    expect(button).toBeDisabled();
    expect(button).toHaveAttribute('title', AGENT_OPEN_REASON);
  });

  it('offers again once the session is over', () => {
    show([], agentControl(agentSessionFixture({ ended: true })));
    expect(screen.getByRole('button', { name: EDIT_LABEL })).toBeEnabled();
  });
});
