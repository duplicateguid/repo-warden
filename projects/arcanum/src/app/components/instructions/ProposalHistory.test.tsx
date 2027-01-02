import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { AGENT_AT_WORK_REASON } from './agentAtWork';
import { proposalFixture } from './passFixtures';
import { ProposalHistory, VIEW_LABEL, type ProposalHistoryProps } from './ProposalHistory';
import { UNDO_LABEL } from './proposalText';
import { TABLE_REPOS } from './tableFixture';

const HOUR_MS = 3_600_000;
const ago = (hours: number) => new Date(Date.now() - hours * HOUR_MS).toISOString();
const older = proposalFixture({ id: 'older', repoId: 'kite', pass: 'remove', status: 'applied', changedAt: ago(4) });
const newer = proposalFixture({ id: 'newer', status: 'applied', undoable: true, changedAt: ago(1) });
const givenUp = proposalFixture({ id: 'given-up', status: 'discarded', changedAt: ago(5) });

const show = (fields: Partial<ProposalHistoryProps> = {}) => {
  const handlers = { onOpen: vi.fn(), onUndo: vi.fn() };
  render(<ProposalHistory repos={TABLE_REPOS} proposals={[older, givenUp, newer]} undoLost={[]} {...handlers} {...fields} />);
  return handlers;
};
const heading = () => screen.getByRole('button', { name: /History/ });
const rows = () => screen.queryAllByRole('listitem').map((row) => row.textContent);
const buttons = (name: string) => screen.queryAllByRole('button', { name });

describe('ProposalHistory', () => {
  it.each(['open', 'unfinished', 'undone'] as const)('is left out while all there is is %s', (status) => {
    show({ proposals: [proposalFixture({ status })] });
    expect(screen.queryByRole('region')).toBeNull();
  });

  it('is closed to begin with, and lists the latest first, saying what can no longer be undone', () => {
    show();
    expect(heading()).toHaveTextContent('History (3)');
    expect(heading()).toHaveAttribute('aria-expanded', 'false');
    expect(rows()).toEqual([]);
    fireEvent.click(heading());
    expect(heading()).toHaveAttribute('aria-expanded', 'true');
    expect(rows()).toEqual([
      '~/.claude/CLAUDE.md · Shorten1 file · applied 1h agoUndoView',
      'Kite · ~/.claude/CLAUDE.md · Remove1 file · applied 4h ago · files changed since, no undoView',
      '~/.claude/CLAUDE.md · Shorten1 file · given up 5h agoView',
    ]);
    fireEvent.click(heading());
    expect(rows()).toEqual([]);
  });

  it('opens one, and undoes one', () => {
    const { onOpen, onUndo } = show();
    fireEvent.click(heading());
    fireEvent.click(buttons(VIEW_LABEL)[1]);
    expect(onOpen).toHaveBeenCalledWith(older);
    fireEvent.click(buttons(UNDO_LABEL)[0]);
    expect(onUndo).toHaveBeenCalledWith(newer);
  });

  it('undoes nothing where an agent works, and still shows it', () => {
    show({ proposals: [{ ...newer, realRepoId: 'kite' }], agentRepoIds: ['kite'] });
    fireEvent.click(heading());
    expect(buttons(UNDO_LABEL)[0]).toBeDisabled();
    expect(buttons(UNDO_LABEL)[0]).toHaveAttribute('title', AGENT_AT_WORK_REASON);
    expect(buttons(VIEW_LABEL)[0]).toBeEnabled();
  });

  it('says what was deleted to make room', () => {
    const lost = { createdAt: '', droppedAt: new Date().toISOString() };
    show({
      proposals: [],
      undoLost: [
        { ...lost, id: 'l1', files: [{ path: '~/x\u200B', action: 'change' }] },
        { ...lost, id: 'l2', files: [] },
      ],
    });
    expect(heading()).toHaveTextContent('History (0)');
    fireEvent.click(heading());
    expect(screen.getByRole('note')).toHaveTextContent('~/xU+200B · deleted just now');
    expect(screen.getByRole('note')).toHaveTextContent('a damaged record · deleted just now');
  });
});
