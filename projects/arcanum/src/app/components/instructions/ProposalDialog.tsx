/**
 * One proposal, over the page: why it was made, what would change in each file,
 * and the buttons that approve, discard or undo it. Nothing is written before
 * Approve. The preview of a fix is deleted when it is closed.
 */
import { useEffect, useRef } from 'react';
import { X } from 'lucide-react';
import { Dialog, DialogContent, DialogTitle } from '@loom/ui/dialog';
import type { InstructionFinding, InstructionProposal, InstructionProposalDetail } from '../../api/client';
import { TOOLBAR_PRIMARY, TOOLBAR_SECONDARY } from '../../lib/controls';
import { formatRelativeTime } from '../../lib/relativeTime';
import { atWorkReason } from './agentAtWork';
import { FileDiff } from './FileDiff';
import { Visible } from './hiddenText';
import { repoName, TOOL_LABELS, type RepoNames } from './instructionRows';
import { KIND_META } from './kindMeta';
import { passLabel, reasonText, UNDO_LABEL, YOUR_FILES } from './proposalText';
import { previewShown, useClosedPreview, useProposal, type ProposalActionName, type ProposalState } from './useProposal';

export { UNDO_LABEL } from './proposalText';
export type { ProposalActionName } from './useProposal';

export const UNREAD_TITLE = 'Proposed change';
export const LOADING_PROPOSAL = 'Reading the proposal…';
export const CLOSE_PROPOSAL_LABEL = 'Close';
export const APPROVE_LABEL = 'Approve';
export const DISCARD_LABEL = 'Discard';
export const RUN_AGAIN_LABEL = 'Make it again';
export const STALE_NOTE = 'The files changed since this was made, so it can no longer be applied.';
export const NO_UNDO_NOTE = 'The files changed since, so this can no longer be undone.';
export const PARTLY_UNDONE_NOTE =
  'This change stopped half-way: not all of its files were written or put back. Undo puts back the files it can. Discard gives it up, and keeps the copies of the old texts.';

const MUTED = 'text-[var(--arc-text-muted)]';

const STATUS_TEXT: Record<InstructionProposal['status'], string> = {
  open: 'nothing is written until you approve',
  applied: 'applied',
  undone: 'undone',
  discarded: 'given up',
  unfinished: 'unfinished',
};

/** `Drafted by Claude 2h ago · Shorten · for the finding “Weight”`. */
function byline(proposal: InstructionProposalDetail, findings: ReadonlyArray<InstructionFinding>): string {
  const { tool, pass, createdAt, findingId, status } = proposal;
  const maker = tool === 'claude' || tool === 'copilot' ? `Drafted by ${TOOL_LABELS[tool]}` : 'Made by Arcanum';
  const finding = findings.find((each) => each.id === findingId);
  return [
    `${maker} ${formatRelativeTime(createdAt)}`,
    pass && passLabel(pass),
    finding && `for the finding “${KIND_META[finding.kind].label}”`,
    STATUS_TEXT[status],
  ]
    .filter(Boolean)
    .join(' · ');
}

function title({ repoId, status }: InstructionProposal, repos: RepoNames): string {
  const change = status === 'applied' ? 'Applied change' : UNREAD_TITLE;
  return repoId ? `${change} in ${repoName(repos, repoId)}` : `${change} to ${YOUR_FILES}`;
}

/** Where an approval writes, said before it is given. */
const writeNote = ({ repoId }: InstructionProposal) =>
  repoId
    ? 'Approving writes the files in the repository’s checkout and leaves them uncommitted.'
    : 'Approving writes the files in place.';

/** It waits, but can no longer be applied. */
const isOutdated = ({ status, stale, problem }: InstructionProposalDetail) => status === 'open' && (stale || problem !== '');

function Problem({ text }: Readonly<{ text: string }>) {
  if (!text) return null;
  return (
    <p role="alert" className="break-words text-sm text-[var(--arc-text-primary)]">
      <Visible text={text} />
    </p>
  );
}

function Notices({ proposal }: Readonly<{ proposal: InstructionProposalDetail }>) {
  const { status, stale, problem } = proposal;
  if (stale && status === 'open') return <Problem text={STALE_NOTE} />;
  if (stale && status === 'applied') return <Problem text={NO_UNDO_NOTE} />;
  return (
    <>
      {status === 'unfinished' && <p className="text-sm">{PARTLY_UNDONE_NOTE}</p>}
      <Problem text={problem} />
    </>
  );
}

function Body({ state, findings, repos, atWork }: Readonly<{
  state: ProposalState;
  findings: ReadonlyArray<InstructionFinding>;
  repos: RepoNames;
  atWork: string;
}>) {
  const { data, loadError, actionError } = state;
  if (loadError) return <Problem text={loadError} />;
  if (!data) return <p className={`text-sm ${MUTED}`}>{LOADING_PROPOSAL}</p>;
  const outdated = isOutdated(data); // the diff is of texts that are no longer there
  return (
    <>
      <p className={`text-[12px] ${MUTED}`}>{byline(data, findings)}</p>
      <p className="break-words text-[var(--arc-text-secondary)]">
        <Visible text={reasonText(data)} />
      </p>
      {!outdated && <Problem text={actionError} />}
      <Problem text={atWork} />
      <Notices proposal={data} />
      {!outdated && data.changes.map((change) => <FileDiff key={change.path} change={change} repos={repos} />)}
      {data.status === 'open' && !outdated && <p className={`text-xs ${MUTED}`}>{writeNote(data)}</p>}
    </>
  );
}

interface Button {
  label: string;
  run: () => void;
  primary?: boolean;
  disabled?: boolean;
}

/** What can be done with the proposal as it is. */
function buttons(
  proposal: InstructionProposalDetail,
  { busy, act }: ProposalState,
  atWork: boolean,
  onRunAgain?: (proposal: InstructionProposal) => void,
): Button[] {
  const action = (label: string, name: ProposalActionName, fields: Partial<Button> = {}): Button => ({
    label,
    run: () => act(name),
    ...fields,
    disabled: busy !== null || fields.disabled,
  });
  const discard = action(DISCARD_LABEL, 'discard');
  switch (proposal.status) {
    case 'open':
      if (!isOutdated(proposal)) return [discard, action(APPROVE_LABEL, 'apply', { primary: true, disabled: atWork })];
      return onRunAgain ? [{ label: RUN_AGAIN_LABEL, run: () => onRunAgain(proposal), primary: true, disabled: atWork }] : [];
    case 'applied':
      return proposal.undoable ? [action(UNDO_LABEL, 'undo', { disabled: atWork })] : [];
    case 'unfinished':
      // Undo puts back what it can even where the server names a problem.
      return [discard, action(UNDO_LABEL, 'undo', { primary: true, disabled: atWork })];
    case 'undone':
    case 'discarded':
      return [];
  }
}

function Footer({ state, atWork, onRunAgain }: Readonly<{
  state: ProposalState;
  atWork: boolean;
  onRunAgain?: (proposal: InstructionProposal) => void;
}>) {
  const shown = state.data ? buttons(state.data, state, atWork, onRunAgain) : [];
  return (
    <div className="flex flex-wrap items-center justify-end gap-2 border-t border-[var(--arc-border)] px-4 py-2.5">
      <span className={`mr-auto text-[11.5px] ${MUTED}`}>Esc to close</span>
      {shown.map(({ label, run, primary, disabled }) => (
        <button
          key={label}
          type="button"
          onClick={run}
          disabled={disabled}
          className={primary ? TOOLBAR_PRIMARY : TOOLBAR_SECONDARY}
        >
          {label}
        </button>
      ))}
    </div>
  );
}

/** The button that opened the proposal, or the one for it that has replaced it. */
function proposalButton(opener: HTMLElement | null, id: string): HTMLElement | undefined {
  if (opener?.isConnected && opener !== document.body) return opener;
  return Array.from(document.querySelectorAll<HTMLElement>('[data-proposal]')).find((each) => each.dataset.proposal === id);
}

export interface ProposalDialogProps {
  /** The `proposal` field of the address; null closes the dialog. */
  proposalId: string | null;
  /** The findings of the report, to name the one a proposal answers. */
  findings: ReadonlyArray<InstructionFinding>;
  repos?: RepoNames;
  /** The repositories that an agent session works in, where nothing is written. */
  agentRepoIds?: ReadonlyArray<string>;
  onClose: () => void;
  /** Called after apply, discard or undo was tried, whether or not it worked. */
  onChanged?: (action: ProposalActionName) => void;
  /** Called after one of them worked, with the proposal as it is then, if there still is one. */
  onDone?: (action: ProposalActionName, id: string, after?: InstructionProposalDetail) => void;
  /** Makes an out-of-date proposal again; without it the button is left out. */
  onRunAgain?: (proposal: InstructionProposal) => void;
}

function ProposalModal({
  id,
  findings,
  repos = [],
  agentRepoIds = [],
  onClose,
  onChanged,
  onDone,
  onRunAgain,
  onPreview,
}: Readonly<Omit<ProposalDialogProps, 'proposalId'> & { id: string; onPreview: (id: string) => void }>) {
  const state = useProposal(id, onChanged, onDone);
  const atWork = state.data ? atWorkReason(agentRepoIds, state.data) : '';
  const preview = previewShown(state);
  useEffect(() => {
    if (preview !== null) onPreview(preview);
  }, [preview, onPreview]);
  const opener = useRef<HTMLElement | null>(null);

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent
        onOpenAutoFocus={() => {
          opener.current = document.activeElement as HTMLElement | null;
        }}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          proposalButton(opener.current, id)?.focus();
        }}
        // The primitive's own close button makes way for the one in the header.
        className="flex max-h-[calc(100vh-7rem)] flex-col gap-0 p-0 text-[13px] sm:max-w-[780px] bg-[var(--arc-bg-deep)] border-[var(--arc-border)] text-[var(--arc-text-primary)] [&>button]:hidden"
      >
        <div className="flex items-center gap-2.5 border-b border-[var(--arc-border)] px-4 py-3">
          <DialogTitle className="min-w-0 flex-1 break-words text-[15px] leading-5">
            <Visible text={state.data ? title(state.data, repos) : UNREAD_TITLE} />
          </DialogTitle>
          <button
            type="button"
            onClick={onClose}
            aria-label={CLOSE_PROPOSAL_LABEL}
            title={CLOSE_PROPOSAL_LABEL}
            className="flex h-[26px] w-[30px] items-center justify-center rounded-md border border-[var(--arc-border)] text-[var(--arc-text-secondary)] hover:bg-[var(--arc-bg-hover)]"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
        {/* Focusable, so that the keyboard can scroll it. */}
        <div tabIndex={0} role="region" aria-label="Proposed files" className="flex min-h-0 flex-1 flex-col gap-3 overflow-auto px-5 py-3.5">
          <Body state={state} findings={findings} repos={repos} atWork={atWork} />
        </div>
        <Footer state={state} atWork={atWork !== ''} onRunAgain={onRunAgain} />
      </DialogContent>
    </Dialog>
  );
}

/** The dialog for the proposal the address names, if it names one. */
export function ProposalDialog({ proposalId, ...props }: Readonly<ProposalDialogProps>) {
  const onPreview = useClosedPreview(proposalId);
  if (!proposalId) return null;
  return <ProposalModal key={proposalId} id={proposalId} onPreview={onPreview} {...props} />;
}
