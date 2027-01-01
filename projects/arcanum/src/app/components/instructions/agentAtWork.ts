/**
 * What an agent session and the running pass keep from being done in a
 * repository. A file of the user's own that is linked into a repository goes
 * with that repository.
 */
import type { InstructionPass, InstructionProposal, InstructionsReport } from '../../api/client';
import { isOpen, type AgentSession } from './agentSession';

export const AGENT_AT_WORK_REASON = 'An agent is working in this repository';
export const SHORTENING_REASON = 'A file of this repository is being shortened. Wait until that ends, or cancel it.';

/** What a file, a finding and a proposal have alike. */
interface Placed {
  repoId: string;
  realRepoId?: string;
}

const isIn = ({ repoId, realRepoId }: Placed, id: string) => repoId === id || realRepoId === id;

/** The repositories with a session: those the server names, and the one that was just started here. */
export const agentRepos = (named: ReadonlyArray<string>, session: AgentSession | null): ReadonlyArray<string> =>
  isOpen(session) && !named.includes(session.repoId) ? [...named, session.repoId] : named;

/** Why nothing can be done about it while an agent session is open, or nothing. */
export const atWorkReason = (agentRepoIds: ReadonlyArray<string>, placed: Placed) =>
  agentRepoIds.some((id) => isIn(placed, id)) ? AGENT_AT_WORK_REASON : '';

/** Whether the pass works on a file of the repository. */
export function isShorteningIn(report: InstructionsReport, pass: InstructionPass | null, repoId: string): boolean {
  if (pass?.status !== 'running') return false;
  const file = report.files.find(({ id }) => id === pass.fileId);
  return isIn({ repoId: pass.repoId, realRepoId: file?.realRepoId }, repoId);
}

/** How many of the listed drafts go when an agent session starts in the repository. */
export const draftsIn = (proposals: ReadonlyArray<InstructionProposal>, repoId: string) =>
  proposals.filter((proposal) => proposal.status === 'open' && isIn(proposal, repoId)).length;
