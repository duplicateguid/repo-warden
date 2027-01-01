/**
 * What the Instructions tab does with proposals: opening and closing one,
 * making a fix, undoing, and what is read again and said after each.
 */
import { useCallback, useEffect, useRef } from 'react';
import { toast } from 'sonner';
import {
  api,
  type InstructionFixKind,
  type InstructionPass,
  type InstructionProposal,
  type InstructionProposalDetail,
  type InstructionsReport,
} from '../../api/client';
import { agentRepos } from '../../components/instructions/agentAtWork';
import { isOpen, type AgentSession } from '../../components/instructions/agentSession';
import { isIgnored, repoName, shownSelection, type RepoNames } from '../../components/instructions/instructionRows';
import { REVIEW_LABEL } from '../../components/instructions/Proposals';
import { isFix, UNDO_LABEL, YOUR_FILES } from '../../components/instructions/proposalText';
import { usePass } from '../../components/instructions/usePass';
import type { ProposalActionName } from '../../components/instructions/useProposal';
import { useProposals } from '../../components/instructions/useProposals';
import { errorMessage } from '../../lib/errorMessage';
import type { useFamiliarsParams } from './useFamiliarsParams';

export const DRAFT_READY = 'Draft ready';
export const UNDONE = 'Undone: the files hold their old texts again';
const appliedTo = (where: string) => `Applied to ${where}`;

type Params = ReturnType<typeof useFamiliarsParams>;
type Target = Pick<InstructionProposal, 'id' | 'repoId' | 'fileId'>;

const showError = (err: unknown) => void toast.error(errorMessage(err));

/** The fields of the address that show the row the proposal is about, whatever is filtered. */
function rowFields(report: InstructionsReport | null, repos: RepoNames, { kind, ignored }: Params, { repoId, fileId }: Target) {
  const sel = repoId || fileId;
  if (!report || !sel) return {};
  if (shownSelection(report, repos, kind, sel, ignored) === sel) return { sel };
  const file = report.files.find((each) => each.id === sel);
  return { sel, kind: null, ignored: ignored || (file !== undefined && isIgnored(report, file)) };
}

export function useProposalFlow(
  report: InstructionsReport | null,
  repos: RepoNames,
  params: Params,
  refresh: () => Promise<void>,
  session: AgentSession | null,
) {
  const proposals = useProposals(isOpen(session));
  const agentRepoIds = agentRepos(proposals.agentRepoIds, session);
  const { reload } = proposals;
  // Read by what runs after a request or from a toast: the address may have changed by then.
  const latest = useRef({ report, repos, params });
  latest.current = { report, repos, params };

  // A new report can have deleted a draft, or changed what can be undone.
  const checkedAt = report?.checkedAt;
  const seen = useRef(checkedAt);
  useEffect(() => {
    if (seen.current && seen.current !== checkedAt) reload();
    seen.current = checkedAt;
  }, [checkedAt, reload]);

  const close = useCallback(() => latest.current.params.set({ proposal: null }), []);
  const open = useCallback((target: Target) => {
    const now = latest.current;
    now.params.set({ proposal: target.id, ...rowFields(now.report, now.repos, now.params, target) });
  }, []);

  const passEnded = useCallback(
    (pass?: InstructionPass) => {
      void refresh();
      reload();
      if (pass?.status !== 'succeeded' || !pass.proposalId) return;
      const { proposalId: id, repoId, fileId } = pass;
      toast.success(DRAFT_READY, { action: { label: REVIEW_LABEL, onClick: () => open({ id, repoId, fileId }) } });
    },
    [refresh, reload, open],
  );
  const passes = usePass(passEnded);

  const fix = useCallback(
    async (findingId: string, kind: InstructionFixKind) => {
      const { proposalId } = await api.fixInstructionFinding(findingId, kind);
      const finding = latest.current.report?.findings.find((each) => each.id === findingId);
      open({ id: proposalId, repoId: finding?.repoId ?? '', fileId: '' });
    },
    [open],
  );

  // The server reads the files again by itself, but no event says when it has.
  const changed = useCallback(
    (action: ProposalActionName) => {
      if (action !== 'discard') void refresh();
      reload();
    },
    [refresh, reload],
  );
  const undo = useCallback(
    ({ id }: Pick<InstructionProposal, 'id'>) => {
      api
        .undoInstructionProposal(id)
        .then(() => toast.success(UNDONE), showError)
        .finally(() => changed('undo'));
    },
    [changed],
  );

  /** After an action that worked. One that left the proposal unfinished keeps it open. */
  const done = useCallback(
    (action: ProposalActionName, id: string, after?: InstructionProposalDetail) => {
      if (after?.status === 'unfinished') return;
      if (latest.current.params.proposal === id) close();
      if (action === 'undo') toast.success(UNDONE);
      if (action !== 'apply' || !after) return;
      const where = after.repoId ? repoName(latest.current.repos, after.repoId) : YOUR_FILES;
      toast.success(appliedTo(where), { action: { label: UNDO_LABEL, onClick: () => undo({ id }) } });
    },
    [close, undo],
  );

  const { start } = passes;
  const runAgain = useCallback(
    async ({ pass, fileId, findingId }: InstructionProposal) => {
      close();
      try {
        // The report has to know the files as they are now.
        await refresh();
        await (isFix(pass) ? fix(findingId, pass) : start(fileId));
      } catch (err) {
        showError(err);
      }
    },
    [close, refresh, fix, start],
  );

  return { proposals, agentRepoIds, passes, open, close, fix, changed, done, undo, runAgain };
}
