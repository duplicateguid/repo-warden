/**
 * "History", below the tables and closed to begin with: what was applied, with
 * Undo while the files still allow it, and the unfinished changes given up.
 */
import { useState } from 'react';
import type { InstructionProposal, InstructionProposalLostUndo } from '../../api/client';
import { accentAction } from '../../lib/controls';
import { formatRelativeTime } from '../../lib/relativeTime';
import { atWorkReason } from './agentAtWork';
import { Visible } from './hiddenText';
import type { RepoNames } from './instructionRows';
import { LIST_HEADING, MUTED, ProposalRow } from './ProposalRow';
import { filesText, proposalTitle, UNDO_LABEL } from './proposalText';

export const HISTORY_LABEL = 'History';
export const VIEW_LABEL = 'View';
export const GIVEN_UP_STATUS = 'given up';
export const NO_UNDO_STATUS = 'files changed since, no undo';
export const DAMAGED_RECORD = 'a damaged record';

const isPast = ({ status }: InstructionProposal) => status === 'applied' || status === 'discarded';
const latestFirst = (a: InstructionProposal, b: InstructionProposal) => Date.parse(b.changedAt) - Date.parse(a.changedAt);

/** `1 file · applied 4h ago · files changed since, no undo`. */
function outcome({ status, files, changedAt, undoable }: InstructionProposal): string {
  const what = status === 'discarded' ? GIVEN_UP_STATUS : status;
  const noUndo = status === 'applied' && !undoable && NO_UNDO_STATUS;
  return [filesText(files.length), `${what} ${formatRelativeTime(changedAt)}`, noUndo].filter(Boolean).join(' · ');
}

/** What was deleted to make room while it could still be undone. */
function LostUndo({ lost }: Readonly<{ lost: InstructionProposalLostUndo[] }>) {
  if (lost.length === 0) return null;
  return (
    <div role="note" className="px-2 py-1.5">
      <p>
        These changes were deleted from the history to make room. They can no longer be undone, and the copies of the texts they
        replaced are gone with them.
      </p>
      <ul className={`list-disc pl-5 text-[11.5px] ${MUTED}`}>
        {lost.map((each) => (
          <li key={each.id} className="break-words">
            <Visible text={each.files.map((file) => file.path).join(', ') || DAMAGED_RECORD} />
            {` · deleted ${formatRelativeTime(each.droppedAt)}`}
          </li>
        ))}
      </ul>
    </div>
  );
}

export interface ProposalHistoryProps {
  repos: RepoNames;
  proposals: InstructionProposal[];
  undoLost: InstructionProposalLostUndo[];
  /** The repositories that an agent session works in, where nothing is undone. */
  agentRepoIds?: ReadonlyArray<string>;
  onOpen: (proposal: InstructionProposal) => void;
  onUndo: (proposal: InstructionProposal) => void;
}

/** Left out while nothing was applied. */
export function ProposalHistory({ repos, proposals, undoLost, agentRepoIds = [], onOpen, onUndo }: Readonly<ProposalHistoryProps>) {
  const [open, setOpen] = useState(false);
  const past = proposals.filter(isPast).sort(latestFirst);
  if (past.length === 0 && undoLost.length === 0) return null;
  return (
    <section aria-label={HISTORY_LABEL} className="mt-5 text-xs text-[var(--arc-text-primary)]">
      <h2>
        <button type="button" aria-expanded={open} onClick={() => setOpen(!open)} className={`flex w-full justify-center gap-2 py-1 ${LIST_HEADING}`}>
          <span aria-hidden="true">{open ? '▾' : '▸'}</span>
          {HISTORY_LABEL} ({past.length})
        </button>
      </h2>
      {open && (
        <>
          <ul>
            {past.map((proposal) => (
              <ProposalRow
                key={proposal.id}
                name={proposalTitle(proposal, repos)}
                sub={outcome(proposal)}
                action={
                  <span className="flex gap-1.5">
                    {proposal.undoable && (
                      <button
                        type="button"
                        className={accentAction('purple', 'sm')}
                        disabled={atWorkReason(agentRepoIds, proposal) !== ''}
                        title={atWorkReason(agentRepoIds, proposal) || undefined}
                        onClick={() => onUndo(proposal)}
                      >
                        {UNDO_LABEL}
                      </button>
                    )}
                    <button type="button" data-proposal={proposal.id} className={accentAction('purple', 'sm')} onClick={() => onOpen(proposal)}>
                      {VIEW_LABEL}
                    </button>
                  </span>
                }
              />
            ))}
          </ul>
          <LostUndo lost={undoLost} />
        </>
      )}
    </section>
  );
}
