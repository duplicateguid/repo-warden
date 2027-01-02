import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { AGENT_AT_WORK_REASON } from './agentAtWork';
import { passFixture, passState, proposalFixture } from './passFixtures';
import { Proposals, REVIEW_LABEL, WAITING_LABEL, type ProposalsProps } from './Proposals';
import { TABLE_REPORT, TABLE_REPOS } from './tableFixture';
import type { ProposalsState } from './useProposals';

const list = (fields: Partial<ProposalsState> = {}): ProposalsState => ({
  proposals: [],
  undoLost: [],
  dropped: [],
  agentRepoIds: [],
  error: '',
  reload: vi.fn(),
  dismissDropped: vi.fn(),
  ...fields,
});

const show = (fields: Partial<ProposalsProps> = {}) => {
  const onOpen = vi.fn();
  render(
    <Proposals report={TABLE_REPORT} repos={TABLE_REPOS} proposals={list()} passes={passState()} onOpen={onOpen} {...fields} />,
  );
  return onOpen;
};
const section = () => screen.queryByRole('region', { name: WAITING_LABEL });
const rows = () => screen.getAllByRole('listitem').map((row) => row.textContent);

describe('Proposals', () => {
  it('is left out with nothing to say', () => {
    show();
    expect(section()).toBeNull();
  });

  it('lists what waits and the running pass, and opens one', () => {
    const unfinished = proposalFixture({
      id: 'p2',
      repoId: 'kite',
      pass: 'migrate',
      status: 'unfinished',
      files: [
        { path: 'a', action: 'change' },
        { path: 'b', action: 'remove' },
      ],
    });
    const onOpen = show({
      proposals: list({
        proposals: [
          proposalFixture(),
          unfinished,
          proposalFixture({ id: 'p3', status: 'applied' }),
          proposalFixture({ id: 'p4', status: 'discarded' }),
        ],
      }),
      passes: passState({ pass: passFixture(), running: true }),
    });
    expect(section()).toHaveTextContent('Waiting for you (3)');
    expect(rows()).toEqual([
      'CLAUDE.md · ShortenClaude is working · started just nowrunning',
      '~/.claude/CLAUDE.md · Shorten1 file · just nowreadyReview',
      'Kite · Move into AGENTS.md2 files · just nowunfinishedReview',
    ]);
    const buttons = screen.getAllByRole('button', { name: REVIEW_LABEL });
    expect(buttons[1]).toHaveAttribute('data-proposal', 'p2');
    fireEvent.click(buttons[1]);
    expect(onOpen).toHaveBeenCalledWith(unfinished);
  });

  it('is left out when all that is listed is past', () => {
    show({ proposals: list({ proposals: [proposalFixture({ status: 'applied' })] }) });
    expect(section()).toBeNull();
  });

  it('keeps a draft to be read while an agent works in its repository, saying so', () => {
    show({ proposals: list({ proposals: [proposalFixture({ repoId: 'kite' })] }), agentRepoIds: ['kite'] });
    expect(rows()[0]).toContain(AGENT_AT_WORK_REASON);
    expect(screen.getByRole('button', { name: REVIEW_LABEL })).toBeEnabled();
  });

  it('says that a draft was deleted with its file changed, until that is dismissed', () => {
    const proposals = list({ dropped: [{ id: 'd1', repoId: '', droppedAt: '', files: [{ path: '~/x\u200B', action: 'change' }] }] });
    show({ proposals });
    expect(section()).toHaveTextContent('Waiting for you (0)');
    expect(screen.getByRole('status')).toHaveTextContent('The draft for ~/xU+200B was deleted, because the file changed.');
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }));
    expect(proposals.dismissDropped).toHaveBeenCalledWith('d1');
  });

  it('says why the list cannot be read', () => {
    show({ proposals: list({ error: 'down' }) });
    expect(screen.getByRole('alert')).toHaveTextContent('down');
  });
});
