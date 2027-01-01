/** The part of a repository's pane that opens an agent in the terminal below, or says that one is open. */
import type { InstructionAgentSessionKind, InstructionFinding, InstructionRepo, InstructionsReport } from '../../api/client';
import { accentAction } from '../../lib/controls';
import { AGENT_SESSION_LABELS, isOpen, type AgentSessionControl } from './agentSession';
import { TOOL_LABELS } from './instructionRows';
import { PaneSection } from './PaneSection';

export const END_SESSION_LABEL = 'End session';
export const AGENT_OPEN_REASON = 'An agent terminal is already open.';
export const AGENT_NOTE =
  'You steer it there. It asks as your own settings have it; Arcanum makes no proposal and keeps no copy. The report is checked again when the session ends.';

const BUTTON = accentAction('purple', 'sm');

/** What an agent is started for, by what the repository has; nothing where it has nothing. */
function kindFor(repo: InstructionRepo, findings: ReadonlyArray<InstructionFinding>): InstructionAgentSessionKind | null {
  const has = (kind: InstructionFinding['kind']) => findings.some((finding) => finding.kind === kind);
  if (has('missing')) return 'draft';
  if (has('drift')) return 'shared_source';
  return repo.fileIds.length > 0 || findings.length > 0 ? 'work' : null;
}

/** Said on the button: starting a session deletes the drafts that wait there. */
export const discardsText = (drafts: number) => `Discards ${drafts} ${drafts === 1 ? 'draft' : 'drafts'}`;

export function AgentSection({
  report,
  repo,
  findings,
  agent,
  drafts = 0,
  blocked = '',
}: Readonly<{
  report: InstructionsReport;
  repo: InstructionRepo;
  findings: ReadonlyArray<InstructionFinding>;
  agent: AgentSessionControl;
  /** How many drafts wait in the repository. */
  drafts?: number;
  /** Why no session can start here now, or nothing. */
  blocked?: string;
}>) {
  const { session } = agent;
  const open = isOpen(session);
  if (open && session.repoId === repo.repoId) {
    return (
      <PaneSection title="Agent">
        <p className="flex items-center gap-2 font-medium">
          <span aria-hidden="true">●</span>
          {TOOL_LABELS[session.tool]} is open in the terminal below
        </p>
        <p className="mt-1 text-[var(--arc-text-muted)]">{AGENT_NOTE}</p>
        <button type="button" className={`mt-2 ${BUTTON}`} onClick={agent.end}>
          {END_SESSION_LABEL}
        </button>
      </PaneSection>
    );
  }
  const kind = kindFor(repo, findings);
  if (!kind) return null;
  const reason = blocked || (open ? AGENT_OPEN_REASON : '');
  return (
    <PaneSection title="Agent">
      <button
        type="button"
        className={BUTTON}
        disabled={reason !== ''}
        title={reason || undefined}
        onClick={() => agent.start(repo.repoId, kind, report.activeTool)}
      >
        {AGENT_SESSION_LABELS[kind]}
        {drafts > 0 && ` · ${discardsText(drafts)}`}
      </button>
      {blocked && <p className="mt-1 text-[var(--arc-text-muted)]">{blocked}</p>}
    </PaneSection>
  );
}
