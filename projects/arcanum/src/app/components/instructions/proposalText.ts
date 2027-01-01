/** How proposals are worded, wherever one is named. */
import type { InstructionFixKind, InstructionProposal } from '../../api/client';
import { repoName, type RepoNames } from './instructionRows';

/** The fixes with no agent, in the order of their buttons. */
export const FIX_LABELS: Record<InstructionFixKind, string> = { migrate: 'Move into AGENTS.md', remove: 'Remove' };
const PASS_LABELS: Record<string, string> = { ...FIX_LABELS, tighten: 'Shorten' };

export const UNDO_LABEL = 'Undo';
export const YOUR_FILES = 'your files';

export const passLabel = (pass: string) => PASS_LABELS[pass] ?? pass;

export const isFix = (pass: string): pass is InstructionFixKind => pass in FIX_LABELS;

/** A fix that waits exists only while its diff is open. */
export const isPreview = ({ status, pass }: InstructionProposal) => status === 'open' && isFix(pass);

export const filesText = (count: number) => `${count} ${count === 1 ? 'file' : 'files'}`;

/** `rung · AGENTS.md · Shorten`: the repository, the file when there is one, and what made it. */
export const proposalTitle = ({ repoId, files, pass }: InstructionProposal, repos: RepoNames) =>
  [repoId && repoName(repos, repoId), files.length === 1 && files[0].path, pass && passLabel(pass)].filter(Boolean).join(' · ');
