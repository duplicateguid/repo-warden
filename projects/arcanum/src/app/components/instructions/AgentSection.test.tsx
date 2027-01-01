import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { InstructionFinding, InstructionFindingKind } from '../../api/client';
import { AGENT_OPEN_REASON, AgentSection } from './AgentSection';
import { agentControl, agentSessionFixture } from './passFixtures';
import { TABLE_REPORT } from './tableFixture';

const REPO = TABLE_REPORT.repos.find((repo) => repo.repoId === 'kite')!;
const finding = (kind: InstructionFindingKind): InstructionFinding => ({ id: kind, kind, fileId: '', repoId: 'kite', text: kind, tool: '' });

const show = (kinds: InstructionFindingKind[], agent = agentControl(), fileIds = REPO.fileIds) => {
  render(<AgentSection report={TABLE_REPORT} repo={{ ...REPO, fileIds }} findings={kinds.map(finding)} agent={agent} />);
  return agent;
};
const names = () => screen.queryAllByRole('button').map((button) => button.textContent);

describe('AgentSection', () => {
  // deferred: instructions-ux
  it.skip.each([
    { kinds: ['missing'], files: [], offered: ['Draft instructions', 'Work on these with an agent'] },
    { kinds: ['drift'], files: ['a'], offered: ['Give one shared source', 'Work on these with an agent'] },
    { kinds: [], files: ['a'], offered: ['Work on these with an agent'] },
    { kinds: [], files: [], offered: [] },
  ] as const)('offers $offered for findings $kinds and files $files', ({ kinds, files, offered }) => {
    show([...kinds], agentControl(), [...files]);
    expect(names()).toEqual(offered);
  });

  // deferred: instructions-ux
  it.skip.each([
    { label: 'Draft instructions', kind: 'draft' },
    { label: 'Give one shared source', kind: 'shared_source' },
    { label: 'Work on these with an agent', kind: 'work' },
  ])('starts $kind with the repository and the active tool', ({ label, kind }) => {
    const agent = show(['missing', 'drift']);
    fireEvent.click(screen.getByRole('button', { name: label }));
    expect(agent.start).toHaveBeenCalledWith('kite', kind, TABLE_REPORT.activeTool);
  });

  it('says that the agent is open below, and ends it', () => {
    const agent = show([], agentControl(agentSessionFixture()));
    expect(screen.getByText(/Claude is open in the terminal below/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'End session' }));
    expect(agent.end).toHaveBeenCalled();
  });

  // deferred: instructions-ux
  it.skip('offers no second terminal while one is open elsewhere', () => {
    show([], agentControl(agentSessionFixture({ repoId: 'busy' })));
    const button = screen.getByRole('button', { name: 'Work on these with an agent' });
    expect(button).toBeDisabled();
    expect(button).toHaveAttribute('title', AGENT_OPEN_REASON);
  });

  // deferred: instructions-ux
  it.skip('offers again once the session is over', () => {
    show([], agentControl(agentSessionFixture({ ended: true })));
    expect(screen.getByRole('button', { name: 'Work on these with an agent' })).toBeEnabled();
  });
});
