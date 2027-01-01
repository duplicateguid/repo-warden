/**
 * "Waiting for you", above the tables: an agent's drafts, changes that stopped
 * half-way, the pass that runs, and the drafts that were deleted because their
 * files changed. Each row's button opens the review dialog.
 */
import type { InstructionProposal, InstructionProposalDropped, InstructionsReport } from '../../api/client';
import { accentAction } from '../../lib/controls';
import { formatRelativeTime } from '../../lib/relativeTime';
import { atWorkReason } from './agentAtWork';
import { Visible } from './hiddenText';
import { TOOL_LABELS, type RepoNames } from './instructionRows';
import { DISMISS_LABEL } from './PassRun';
import { LIST_HEADING, MUTED, ProposalRow } from './ProposalRow';
import { filesText, passLabel, proposalTitle } from './proposalText';
import type { PassState } from './usePass';
import type { ProposalsState } from './useProposals';

export const WAITING_LABEL = 'Waiting for you';
export const REVIEW_LABEL = 'Review';
export const READY_STATUS = 'ready';
export const RUNNING_STATUS = 'running';

const waits = ({ status }: InstructionProposal) => status === 'open' || status === 'unfinished';

function RunningRow({ report, passes }: Readonly<{ report: InstructionsReport; passes: PassState }>) {
  const { pass, running } = passes;
  if (!pass || !running) return null;
  const name = report.files.find((file) => file.id === pass.fileId)?.name;
  return (
    <ProposalRow
      name={[name, passLabel(pass.kind)].filter(Boolean).join(' · ')}
      sub={`${TOOL_LABELS[pass.tool]} is working · started ${formatRelativeTime(pass.startedAt)}`}
      status={RUNNING_STATUS}
    />
  );
}

function DroppedNotice({ dropped, onDismiss }: Readonly<{ dropped: InstructionProposalDropped; onDismiss: (id: string) => void }>) {
  return (
    <div role="status" className={`flex items-center gap-3 px-2 py-1 ${MUTED}`}>
      <p className="min-w-0 flex-1 break-words">
        The draft for <Visible text={dropped.files.map((file) => file.path).join(', ')} /> was deleted, because the file changed.
      </p>
      <button type="button" className={accentAction('purple', 'sm')} onClick={() => onDismiss(dropped.id)}>
        {DISMISS_LABEL}
      </button>
    </div>
  );
}

export interface ProposalsProps {
  report: InstructionsReport;
  repos: RepoNames;
  proposals: ProposalsState;
  passes: PassState;
  /** The repositories that an agent session works in, where nothing can be approved. */
  agentRepoIds?: ReadonlyArray<string>;
  onOpen: (proposal: InstructionProposal) => void;
}

/** Left out while there is nothing to say. */
export function Proposals({ report, repos, proposals: list, passes, agentRepoIds = [], onOpen }: Readonly<ProposalsProps>) {
  const { proposals, dropped, error, dismissDropped } = list;
  const waiting = proposals.filter(waits);
  const count = waiting.length + (passes.running ? 1 : 0);
  if (count === 0 && dropped.length === 0 && !error) return null;
  return (
    <section aria-label={WAITING_LABEL} className="mb-5 text-xs">
      <h2 className={`mb-1 text-center ${LIST_HEADING}`}>
        {WAITING_LABEL} ({count})
      </h2>
      {error && (
        <p role="alert" className="px-2 py-1 text-[var(--arc-text-primary)]">
          <Visible text={error} />
        </p>
      )}
      <ul className="text-[var(--arc-text-primary)]">
        <RunningRow report={report} passes={passes} />
        {waiting.map((proposal) => (
          <ProposalRow
            key={proposal.id}
            name={proposalTitle(proposal, repos)}
            sub={[filesText(proposal.files.length), formatRelativeTime(proposal.createdAt), atWorkReason(agentRepoIds, proposal)]
              .filter(Boolean)
              .join(' · ')}
            status={proposal.status === 'open' ? READY_STATUS : proposal.status}
            action={
              <button type="button" data-proposal={proposal.id} className={accentAction('purple', 'sm')} onClick={() => onOpen(proposal)}>
                {REVIEW_LABEL}
              </button>
            }
          />
        ))}
      </ul>
      {dropped.map((each) => (
        <DroppedNotice key={each.id} dropped={each} onDismiss={dismissDropped} />
      ))}
    </section>
  );
}
