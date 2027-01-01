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

/** What an agent can be started for, by what the repository has. */
function kindsFor(repo: InstructionRepo, findings: ReadonlyArray<InstructionFinding>): InstructionAgentSessionKind[] {
  const has = (kind: InstructionFinding['kind']) => findings.some((finding) => finding.kind === kind);
  const kinds: InstructionAgentSessionKind[] = [];
  if (has('missing')) kinds.push('draft');
  if (has('drift')) kinds.push('shared_source');
  if (repo.fileIds.length > 0 || findings.length > 0) kinds.push('work');
  return kinds;
}

export function AgentSection({
  report,
  repo,
  findings,
  agent,
}: Readonly<{
  report: InstructionsReport;
  repo: InstructionRepo;
  findings: ReadonlyArray<InstructionFinding>;
  agent: AgentSessionControl;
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
  const kinds = kindsFor(repo, findings);
  if (kinds.length === 0) return null;
  return (
    <PaneSection title="Agent">
      <div className="flex flex-wrap gap-1.5">
        {kinds.map((kind) => (
          <button
            key={kind}
            type="button"
            className={BUTTON}
            disabled={open}
            title={open ? AGENT_OPEN_REASON : undefined}
            onClick={() => agent.start(repo.repoId, kind, report.activeTool)}
          >
            {AGENT_SESSION_LABELS[kind]}
          </button>
        ))}
      </div>
    </PaneSection>
  );
}
