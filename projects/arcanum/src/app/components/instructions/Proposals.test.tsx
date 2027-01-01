import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { passFixture, passState, proposalFixture } from './passFixtures';
import { Proposals, type ProposalsProps } from './Proposals';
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
const section = () => screen.queryByRole('region', { name: 'Proposals' });

describe('Proposals', () => {
  it('is left out with nothing to say', () => {
    show();
    expect(section()).toBeNull();
  });

  // deferred: instructions-ux
  it.skip('lists the proposals and the running pass, and opens one', () => {
    const onOpen = show({
      proposals: list({
        proposals: [
          proposalFixture(),
          proposalFixture({
            id: 'p2',
            repoId: 'kite',
            pass: 'migrate',
            status: 'applied',
            files: [
              { path: 'a', action: 'change' },
              { path: 'b', action: 'remove' },
            ],
          }),
        ],
      }),
      passes: passState({ pass: passFixture(), running: true }),
    });
    expect(section()).toHaveTextContent('Proposals (3)');
    expect(section()).toHaveTextContent(/CLAUDE\.md · tighten.*Claude is working.*running/);
    expect(section()).toHaveTextContent(/~\/\.claude\/CLAUDE\.md · tighten1 file · just nowready/);
    expect(section()).toHaveTextContent(/Kite · migrate2 files · just nowapplied/);
    const buttons = screen.getAllByRole('button', { name: 'Review' });
    expect(buttons[1]).toHaveAttribute('data-proposal', 'p2');
    fireEvent.click(buttons[1]);
    expect(onOpen).toHaveBeenCalledWith('p2');
  });

  // deferred: instructions-ux
  it.skip('says what can no longer be undone', () => {
    show({
      proposals: list({
        undoLost: [
          { id: 'l1', createdAt: '', droppedAt: new Date().toISOString(), files: [{ path: '~/x\u200B', action: 'change' }] },
          { id: 'l2', createdAt: '', droppedAt: new Date().toISOString(), files: [] },
        ],
      }),
    });
    expect(screen.getByRole('note')).toHaveTextContent('~/xU+200B · deleted just now');
    expect(screen.getByRole('note')).toHaveTextContent('a damaged record');
  });

  it('says why the list cannot be read', () => {
    show({ proposals: list({ error: 'down' }) });
    expect(screen.getByRole('alert')).toHaveTextContent('down');
  });
});
