import { request } from './request';
import type {
  ApplyInstructionProposalRequest,
  FixInstructionFindingRequest,
  InstructionPassRequest,
  StartAgentSessionRequest,
} from './generated/instructions';
import type { EditorResponse } from './types/editor';
import type {
  AgentSessionResponse,
  InstructionAgentSessionKind,
  InstructionFileContent,
  InstructionFixKind,
  InstructionFixProposal,
  InstructionPassResponse,
  InstructionProposalDetail,
  InstructionProposalList,
  InstructionSetupInstall,
  InstructionSetupPreview,
  InstructionSetupRow,
  InstructionsReport,
} from './types/instructions';

const INSTRUCTIONS_PATH = '/instructions';
const filePath = (id: string) => `${INSTRUCTIONS_PATH}/files/${encodeURIComponent(id)}`;
const setupPath = (id: string, action: string) => `${INSTRUCTIONS_PATH}/setup/${encodeURIComponent(id)}/${action}`;
const PASSES_PATH = `${INSTRUCTIONS_PATH}/passes`;
const CURRENT_PASS_PATH = `${PASSES_PATH}/current`;
const AGENT_SESSIONS_PATH = `${INSTRUCTIONS_PATH}/agent-sessions`;
const fixPath = (id: string) => `${INSTRUCTIONS_PATH}/findings/${encodeURIComponent(id)}/fix`;
const proposalPath = (id: string) => `${INSTRUCTIONS_PATH}/proposals/${encodeURIComponent(id)}`;
// The one way a proposal is applied. The server compares the body as written.
const APPLY_BODY: ApplyInstructionProposalRequest = { mode: 'write' };

export const instructionsApi = {
  /** The last report of the instruction files the server has built. */
  getInstructions(): Promise<InstructionsReport> {
    return request<InstructionsReport>(INSTRUCTIONS_PATH);
  },

  /** Which of the tools that work on instruction files are in place. */
  getInstructionsSetup(): Promise<InstructionSetupRow[]> {
    return request<InstructionSetupRow[]>(`${INSTRUCTIONS_PATH}/setup`);
  },

  /** What an install of a part of the setup would do. Running it may dry-run a script. */
  previewInstructionSetup(id: string): Promise<InstructionSetupPreview> {
    return request<InstructionSetupPreview>(setupPath(id, 'preview'), { method: 'POST' });
  },

  /** Start the install that the last preview showed. It does not wait for it. */
  installInstructionSetup(id: string): Promise<InstructionSetupInstall> {
    return request<InstructionSetupInstall>(setupPath(id, 'install'), { method: 'POST' });
  },

  /** The last install of a part of the setup. */
  getInstructionSetupStatus(id: string): Promise<InstructionSetupInstall> {
    return request<InstructionSetupInstall>(setupPath(id, 'status'));
  },

  /** Stop the running install of a part of the setup. */
  cancelInstructionSetup(id: string): Promise<InstructionSetupInstall> {
    return request<InstructionSetupInstall>(setupPath(id, 'install'), { method: 'DELETE' });
  },

  /** Read the files again and return what is there. */
  refreshInstructions(): Promise<InstructionsReport> {
    return request<InstructionsReport>(`${INSTRUCTIONS_PATH}/refresh`, { method: 'POST' });
  },

  /** Start the pass that shortens one file. It does not wait for it. */
  startInstructionPass(fileId: string): Promise<InstructionPassResponse> {
    const body: InstructionPassRequest = { kind: 'tighten', fileId };
    return request<InstructionPassResponse>(PASSES_PATH, { method: 'POST', body: JSON.stringify(body) });
  },

  /** The pass that runs, or else the last one; none when there is neither. */
  getInstructionPass(): Promise<InstructionPassResponse> {
    return request<InstructionPassResponse>(CURRENT_PASS_PATH);
  },

  /** Stop the running pass. */
  cancelInstructionPass(): Promise<InstructionPassResponse> {
    return request<InstructionPassResponse>(`${CURRENT_PASS_PATH}/cancel`, { method: 'POST' });
  },

  /**
   * Start an agent session in a job, which a page can then attach to. It is
   * refused with JOBS_UNAVAILABLE_CODE where jobs cannot be run.
   */
  startAgentSession(repoId: string, kind: InstructionAgentSessionKind): Promise<AgentSessionResponse> {
    const body: StartAgentSessionRequest = { repoId, kind };
    return request<AgentSessionResponse>(AGENT_SESSIONS_PATH, { method: 'POST', body: JSON.stringify(body) });
  },

  /** Go on with a session that has ended, in a new job. */
  resumeAgentSession(jobId: string): Promise<AgentSessionResponse> {
    return request<AgentSessionResponse>(`${AGENT_SESSIONS_PATH}/${encodeURIComponent(jobId)}/resume`, { method: 'POST' });
  },

  /** Make the proposal that fixes a finding with no agent. Nothing is written. */
  fixInstructionFinding(findingId: string, fix: InstructionFixKind): Promise<InstructionFixProposal> {
    const body: FixInstructionFindingRequest = { fix };
    return request<InstructionFixProposal>(fixPath(findingId), { method: 'POST', body: JSON.stringify(body) });
  },

  /** The drafts that wait and what was written, with what can no longer be undone and the deleted drafts. */
  listInstructionProposals(): Promise<InstructionProposalList> {
    return request<InstructionProposalList>(`${INSTRUCTIONS_PATH}/proposals`);
  },

  /** A proposal with its diffs and risks, as the files are now. */
  getInstructionProposal(id: string): Promise<InstructionProposalDetail> {
    return request<InstructionProposalDetail>(proposalPath(id));
  },

  /** Write the files of an open proposal the user approved. */
  applyInstructionProposal(id: string): Promise<InstructionProposalDetail> {
    return request<InstructionProposalDetail>(`${proposalPath(id)}/apply`, { method: 'POST', body: JSON.stringify(APPLY_BODY) });
  },

  /** Delete a proposal that waits, or give up an unfinished one. */
  discardInstructionProposal(id: string): Promise<void> {
    return request<void>(`${proposalPath(id)}/discard`, { method: 'POST' });
  },

  /** Put back what the files of an applied proposal held. */
  undoInstructionProposal(id: string): Promise<InstructionProposalDetail> {
    return request<InstructionProposalDetail>(`${proposalPath(id)}/undo`, { method: 'POST' });
  },

  /** Forget the notice of a draft that was deleted because its files changed. */
  dismissInstructionProposalNotice(id: string): Promise<void> {
    return request<void>(`${INSTRUCTIONS_PATH}/proposals/dropped/${encodeURIComponent(id)}`, { method: 'DELETE' });
  },

  /** The content of a file of the last report, read now. */
  getInstructionFile(id: string): Promise<InstructionFileContent> {
    return request<InstructionFileContent>(filePath(id));
  },

  /** Open a file of the last report in the editor. */
  openInstructionFile(id: string): Promise<EditorResponse> {
    return request<EditorResponse>(`${filePath(id)}/open`, { method: 'POST' });
  },
};
