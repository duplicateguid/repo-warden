/**
 * The Proposals section: what waits for the user, newest first, with the pass
 * that runs above them. Each row's button opens the review dialog.
 */
import type { ReactNode } from 'react';
import type { InstructionProposal, InstructionProposalLostUndo, InstructionsReport } from '../../api/client';
import { accentAction } from '../../lib/controls';
import { formatRelativeTime } from '../../lib/relativeTime';
import { Visible } from './hiddenText';
import { repoName, TOOL_LABELS, type RepoNames } from './instructionRows';
import type { PassState } from './usePass';
import type { ProposalsState } from './useProposals';

export const PROPOSALS_LABEL = 'Proposals';
export const REVIEW_LABEL = 'Review';
export const READY_STATUS = 'ready';
export const RUNNING_STATUS = 'running';
export const DAMAGED_RECORD = 'a damaged record';

const MUTED = 'text-[var(--arc-text-muted)]';

const filesText = (count: number) => `${count} ${count === 1 ? 'file' : 'files'}`;

/** `rung · AGENTS.md · tighten`: the repository, the file when there is one, and the pass. */
function rowTitle({ repoId, files, pass }: InstructionProposal, repos: RepoNames): string {
  return [repoId && repoName(repos, repoId), files.length === 1 && files[0].path, pass].filter(Boolean).join(' · ');
}

function Row({ name, sub, status, action }: Readonly<{ name: string; sub: string; status: string; action?: ReactNode }>) {
  return (
    <li className="flex items-center gap-3 border-b border-[var(--arc-border)] px-2 py-1.5 last:border-b-0">
      <span className="min-w-0 flex-1">
        <span className="block break-words font-medium">
          <Visible text={name} />
        </span>
        <span className={`block text-[11.5px] ${MUTED}`}>{sub}</span>
      </span>
      <span className={MUTED}>{status}</span>
      {action}
    </li>
  );
}

function RunningRow({ report, passes }: Readonly<{ report: InstructionsReport; passes: PassState }>) {
  const { pass, running } = passes;
  if (!pass || !running) return null;
  const name = report.files.find((file) => file.id === pass.fileId)?.name;
  return (
    <Row
      name={[name, pass.kind].filter(Boolean).join(' · ')}
      sub={`${TOOL_LABELS[pass.tool]} is working · started ${formatRelativeTime(pass.startedAt)}`}
      status={RUNNING_STATUS}
    />
  );
}

/** What was deleted to make room while it could still be undone. */
function LostUndo({ lost }: Readonly<{ lost: InstructionProposalLostUndo[] }>) {
  if (lost.length === 0) return null;
  return (
    <div role="note" className="px-2 py-1.5">
      <p>
        These proposals were deleted to make room. They can no longer be undone, and the copies of the texts they replaced are gone
        with them.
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

export interface ProposalsProps {
  report: InstructionsReport;
  repos: RepoNames;
  proposals: ProposalsState;
  passes: PassState;
  onOpen: (id: string) => void;
}

/** Left out while there is nothing to say. */
export function Proposals({ report, repos, proposals: list, passes, onOpen }: Readonly<ProposalsProps>) {
  const { proposals, undoLost, error } = list;
  const count = proposals.length + (passes.running ? 1 : 0);
  if (count === 0 && undoLost.length === 0 && !error) return null;
  return (
    <section aria-label={PROPOSALS_LABEL} className="mt-5 text-xs">
      <h2 className="mb-1 text-center text-[11px] font-semibold uppercase tracking-[0.1em] text-[var(--arc-text-secondary)]">
        {PROPOSALS_LABEL} ({count})
      </h2>
      {error && (
        <p role="alert" className="px-2 py-1 text-[var(--arc-text-primary)]">
          <Visible text={error} />
        </p>
      )}
      <ul className="text-[var(--arc-text-primary)]">
        <RunningRow report={report} passes={passes} />
        {proposals.map((proposal) => (
          <Row
            key={proposal.id}
            name={rowTitle(proposal, repos)}
            sub={`${filesText(proposal.files.length)} · ${formatRelativeTime(proposal.createdAt)}`}
            status={proposal.status === 'open' ? READY_STATUS : proposal.status}
            action={
              <button type="button" data-proposal={proposal.id} className={accentAction('purple', 'sm')} onClick={() => onOpen(proposal.id)}>
                {REVIEW_LABEL}
              </button>
            }
          />
        ))}
      </ul>
      <LostUndo lost={undoLost} />
    </section>
  );
}
